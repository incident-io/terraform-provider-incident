package models

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// AgentGrantResourceOrganization names the whole organisation. Its grants carry no
// resource ID: the API takes the organisation from the API key.
const AgentGrantResourceOrganization = "organization"

// WorkflowAgentAccess is the access a workflow's agent steps have when the workflow has
// its own, rather than the Workflows agent's.
type WorkflowAgentAccess struct {
	Grants []AgentGrant `tfsdk:"grants"`
}

// AgentGrant is the privileges an agent holds on one resource.
type AgentGrant struct {
	Resource   AgentGrantResource `tfsdk:"resource"`
	Privileges []types.String     `tfsdk:"privileges"`
}

type AgentGrantResource struct {
	Type types.String `tfsdk:"type"`
	ID   types.String `tfsdk:"id"`
}

var (
	agentGrantResourceAttrTypes = map[string]attr.Type{
		"type": types.StringType,
		"id":   types.StringType,
	}
	agentGrantAttrTypes = map[string]attr.Type{
		"resource":   types.ObjectType{AttrTypes: agentGrantResourceAttrTypes},
		"privileges": types.SetType{ElemType: types.StringType},
	}
	// WorkflowAgentAccessAttrTypes are the attribute types of a workflow's agent_access.
	WorkflowAgentAccessAttrTypes = map[string]attr.Type{
		"grants": types.SetType{ElemType: types.ObjectType{AttrTypes: agentGrantAttrTypes}},
	}
)

// WorkflowAgentAccessToState maps the API's agent access onto state. The API leaves
// agent_access out when the workflow uses the Workflows agent's access, which is also
// what `agent_access = { grants = [] }` asks for. So when planned holds no grants and the
// API has none, planned is returned, or Terraform reports an inconsistent result.
//
// planned is the plan on create and update, and prior state on read.
func WorkflowAgentAccessToState(access *client.WorkflowAgentAccessV2, planned types.Object) types.Object {
	if access == nil || len(access.Grants) == 0 {
		if plannedHasNoGrants(planned) {
			return planned
		}
		return types.ObjectNull(WorkflowAgentAccessAttrTypes)
	}

	grants := lo.Map(access.Grants, func(grant client.WorkflowAgentGrantV2, _ int) attr.Value {
		privileges := lo.Map(grant.Privileges, func(privilege string, _ int) attr.Value {
			return types.StringValue(privilege)
		})
		return types.ObjectValueMust(agentGrantAttrTypes, map[string]attr.Value{
			"resource": types.ObjectValueMust(agentGrantResourceAttrTypes, map[string]attr.Value{
				"type": types.StringValue(string(grant.Resource.Type)),
				"id":   types.StringPointerValue(grant.Resource.Id),
			}),
			"privileges": types.SetValueMust(types.StringType, privileges),
		})
	})

	return types.ObjectValueMust(WorkflowAgentAccessAttrTypes, map[string]attr.Value{
		"grants": types.SetValueMust(types.ObjectType{AttrTypes: agentGrantAttrTypes}, grants),
	})
}

func plannedHasNoGrants(planned types.Object) bool {
	if planned.IsNull() || planned.IsUnknown() {
		return false
	}
	grants, ok := planned.Attributes()["grants"].(types.Set)
	return ok && !grants.IsNull() && !grants.IsUnknown() && len(grants.Elements()) == 0
}

// WorkflowAgentAccessToPayload builds the payload from a configured agent_access. It
// returns nil when the config leaves agent_access out, so the API keeps the workflow's
// current access.
func WorkflowAgentAccessToPayload(ctx context.Context, configured types.Object) (*client.WorkflowAgentAccessPayloadV2, diag.Diagnostics) {
	if configured.IsNull() || configured.IsUnknown() {
		return nil, nil
	}

	var access WorkflowAgentAccess
	diags := configured.As(ctx, &access, basetypes.ObjectAsOptions{})
	if diags.HasError() {
		return nil, diags
	}

	grants := lo.Map(access.Grants, func(grant AgentGrant, _ int) client.WorkflowAgentGrantV2 {
		return client.WorkflowAgentGrantV2{
			Resource: client.WorkflowAgentGrantResourceV2{
				Type: client.WorkflowAgentGrantResourceV2Type(grant.Resource.Type.ValueString()),
				Id:   grant.Resource.ID.ValueStringPointer(),
			},
			Privileges: lo.Map(grant.Privileges, func(privilege types.String, _ int) string {
				return privilege.ValueString()
			}),
		}
	})

	return &client.WorkflowAgentAccessPayloadV2{Grants: &grants}, diags
}
