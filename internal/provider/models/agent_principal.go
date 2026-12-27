package models

import (
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// AgentPrincipalDataSourceModel is the model for looking up an existing agent principal.
type AgentPrincipalDataSourceModel struct {
	ID        types.String `tfsdk:"id"`
	Name      types.String `tfsdk:"name"`
	Kind      types.String `tfsdk:"kind"`
	Source    types.String `tfsdk:"source"`
	Principal types.Object `tfsdk:"principal"`
}

// FromAPI converts an API agent principal into the data source model. Only one made through
// the API has a name, and older ones made in the dashboard have no kind, so both can be null.
func (AgentPrincipalDataSourceModel) FromAPI(principal client.AgentPrincipalV2) AgentPrincipalDataSourceModel {
	return AgentPrincipalDataSourceModel{
		ID:        types.StringValue(principal.Id),
		Name:      types.StringPointerValue(principal.Name),
		Kind:      agentPrincipalKind(principal.Kind),
		Source:    types.StringValue(string(principal.Source)),
		Principal: GrantPrincipal(principal.Principal),
	}
}

func agentPrincipalKind(kind *client.AgentPrincipalV2Kind) types.String {
	if kind == nil {
		return types.StringNull()
	}
	return types.StringValue(string(*kind))
}

// GrantPrincipal is how the API names something as the principal of a grant, in the shape of
// a grant's principal so one can be assigned to the other.
func GrantPrincipal(principal client.AccessGrantPrincipalV2) types.Object {
	return types.ObjectValueMust(AccessGroupPrincipalAttrTypes, map[string]attr.Value{
		"type": types.StringValue(string(principal.Type)),
		"id":   types.StringValue(principal.Id),
	})
}

// AgentPrincipalResourceModel is the Terraform model for an agent principal made through the
// API: one that holds access of its own for a kind of agent, on top of that agent's default.
type AgentPrincipalResourceModel struct {
	ID                types.String `tfsdk:"id"`
	UnlockInDashboard types.Bool   `tfsdk:"unlock_in_dashboard"`
	Name              types.String `tfsdk:"name"`
	Kind              types.String `tfsdk:"kind"`
	Principal         types.Object `tfsdk:"principal"`
}

// FromAPI converts an API agent principal into the resource model. UnlockInDashboard is
// configuration rather than something the API reports, so the caller carries it over.
func (AgentPrincipalResourceModel) FromAPI(principal client.AgentPrincipalV2, unlockInDashboard types.Bool) AgentPrincipalResourceModel {
	return AgentPrincipalResourceModel{
		ID:                types.StringValue(principal.Id),
		UnlockInDashboard: unlockInDashboard,
		Name:              types.StringPointerValue(principal.Name),
		Kind:              agentPrincipalKind(principal.Kind),
		Principal:         GrantPrincipal(principal.Principal),
	}
}

func (m AgentPrincipalResourceModel) ToCreatePayload() client.AgentPrincipalsCreatePayloadV2 {
	return client.AgentPrincipalsCreatePayloadV2{
		Name: m.Name.ValueString(),
		Kind: client.AgentPrincipalsCreatePayloadV2Kind(m.Kind.ValueString()),
	}
}

func (m AgentPrincipalResourceModel) ToUpdatePayload() client.AgentPrincipalsUpdatePayloadV2 {
	return client.AgentPrincipalsUpdatePayloadV2{
		Name: m.Name.ValueString(),
	}
}
