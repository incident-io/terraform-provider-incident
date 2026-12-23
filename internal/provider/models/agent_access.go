package models

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// AgentAccessResourceModel is an agent's default access, found by the agent's kind.
type AgentAccessResourceModel struct {
	Kind   types.String `tfsdk:"kind"`
	Grants types.Set    `tfsdk:"grants"`
}

// AgentAccessGrant is the privileges an agent holds on one resource.
type AgentAccessGrant struct {
	Resource   AgentAccessGrantResource `tfsdk:"resource"`
	Privileges []types.String           `tfsdk:"privileges"`
}

type AgentAccessGrantResource struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

var (
	agentAccessGrantResourceAttrTypes = map[string]attr.Type{
		"type": types.StringType,
		"id":   types.StringType,
	}
	// AgentAccessGrantAttrTypes are the attribute types of one grant.
	AgentAccessGrantAttrTypes = map[string]attr.Type{
		"resource":   types.ObjectType{AttrTypes: agentAccessGrantResourceAttrTypes},
		"privileges": types.SetType{ElemType: types.StringType},
	}
)

// AgentAccessFromAPI maps an agent from the API onto state. The API leaves the
// organisation's ID out, so a grant on the organisation reads back with a null id, as the
// config writes it.
func AgentAccessFromAPI(agent client.AgentV2) AgentAccessResourceModel {
	grants := lo.Map(agent.Grants, func(grant client.AgentGrantV2, _ int) attr.Value {
		privileges := lo.Map(grant.Privileges, func(privilege string, _ int) attr.Value {
			return types.StringValue(privilege)
		})
		return types.ObjectValueMust(AgentAccessGrantAttrTypes, map[string]attr.Value{
			"resource": types.ObjectValueMust(agentAccessGrantResourceAttrTypes, map[string]attr.Value{
				"type": types.StringValue(string(grant.Resource.Type)),
				"id":   types.StringPointerValue(grant.Resource.Id),
			}),
			"privileges": types.SetValueMust(types.StringType, privileges),
		})
	})

	return AgentAccessResourceModel{
		Kind:   types.StringValue(string(agent.Kind)),
		Grants: types.SetValueMust(types.ObjectType{AttrTypes: AgentAccessGrantAttrTypes}, grants),
	}
}

// ToPayload builds the request that sets the agent's grants. They replace every grant the
// agent holds.
func (m AgentAccessResourceModel) ToPayload(ctx context.Context) (client.AgentsUpdateAccessPayloadV2, diag.Diagnostics) {
	var grants []AgentAccessGrant
	diags := m.Grants.ElementsAs(ctx, &grants, false)
	if diags.HasError() {
		return client.AgentsUpdateAccessPayloadV2{}, diags
	}

	return client.AgentsUpdateAccessPayloadV2{
		Grants: lo.Map(grants, func(grant AgentAccessGrant, _ int) client.AgentGrantV2 {
			return client.AgentGrantV2{
				Resource: client.AgentGrantResourceV2{
					Type: client.AgentGrantResourceV2Type(grant.Resource.Type.ValueString()),
					Id:   grant.Resource.ID.ValueStringPointer(),
				},
				Privileges: lo.Map(grant.Privileges, func(privilege types.String, _ int) string {
					return privilege.ValueString()
				}),
			}
		}),
	}, diags
}

// ValidateAgentAccessGrants checks each grant names its resource the way the API expects:
// the organization without an ID, since the API key gives it, and anything else with one.
// Grants still unknown are skipped, as Terraform validates again at apply.
func ValidateAgentAccessGrants(ctx context.Context, grants types.Set, at path.Path, diags *diag.Diagnostics) {
	if grants.IsNull() || grants.IsUnknown() {
		return
	}
	var decoded []AgentAccessGrant
	if grants.ElementsAs(ctx, &decoded, false).HasError() {
		return
	}

	for _, grant := range decoded {
		resourceType, resourceID := grant.Resource.Type, grant.Resource.ID
		if resourceType.IsUnknown() || resourceID.IsUnknown() {
			continue
		}
		isOrganization := resourceType.ValueString() == string(client.AgentGrantResourceV2TypeOrganization)
		switch {
		case isOrganization && !resourceID.IsNull():
			diags.AddAttributeError(at, "Organization grant names an ID",
				"Leave out id for a grant on the organization: the API takes the organization from your API key.")
		case !isOrganization && (resourceID.IsNull() || resourceID.ValueString() == ""):
			diags.AddAttributeError(at, "Grant has no resource ID",
				fmt.Sprintf("A grant on a %s needs the id of the resource it applies to.", resourceType.ValueString()))
		}
	}
}
