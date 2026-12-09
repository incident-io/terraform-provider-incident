package models

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestAgentAccessRoundTrip(t *testing.T) {
	ctx := context.Background()
	agent := client.AgentV2{
		Kind: client.AgentV2KindInvestigations,
		Name: "Investigations",
		Grants: []client.AgentGrantV2{
			{
				Resource:   client.AgentGrantResourceV2{Type: client.AgentGrantResourceV2TypeOrganization},
				Privileges: []string{"chatbots.use", "incidents.view"},
			},
			{
				Resource:   client.AgentGrantResourceV2{Type: "telemetry_data_source", Id: lo.ToPtr("01TELEMETRY")},
				Privileges: []string{"telemetry.query"},
			},
		},
	}

	model := AgentAccessFromAPI(agent)
	assert.Equal(t, "investigations", model.Kind.ValueString())
	require.Len(t, model.Grants.Elements(), 2)

	var grants []AgentAccessGrant
	require.False(t, model.Grants.ElementsAs(ctx, &grants, false).HasError())
	org, found := lo.Find(grants, func(grant AgentAccessGrant) bool {
		return grant.Resource.Type.ValueString() == "organization"
	})
	require.True(t, found)
	assert.True(t, org.Resource.ID.IsNull(), "the organization reads back with no ID, as the config writes it")

	payload, diags := model.ToPayload(ctx)
	require.False(t, diags.HasError())
	assert.ElementsMatch(t, agent.Grants, payload.Grants)
}

func TestAgentAccessFromAPIWithNoGrants(t *testing.T) {
	model := AgentAccessFromAPI(client.AgentV2{Kind: client.AgentV2KindRollout})

	assert.False(t, model.Grants.IsNull())
	assert.Empty(t, model.Grants.Elements())
}

func TestValidateAgentAccessGrants(t *testing.T) {
	grant := func(resourceType string, id types.String) attr.Value {
		return types.ObjectValueMust(AgentAccessGrantAttrTypes, map[string]attr.Value{
			"resource": types.ObjectValueMust(agentAccessGrantResourceAttrTypes, map[string]attr.Value{
				"type": types.StringValue(resourceType),
				"id":   id,
			}),
			"privileges": types.SetValueMust(types.StringType, []attr.Value{types.StringValue("incidents.view")}),
		})
	}
	set := func(grants ...attr.Value) types.Set {
		return types.SetValueMust(types.ObjectType{AttrTypes: AgentAccessGrantAttrTypes}, grants)
	}

	for _, tc := range []struct {
		name   string
		grants types.Set
		errors []string
	}{
		{
			name:   "organization without an ID, and a resource with one",
			grants: set(grant("organization", types.StringNull()), grant("telemetry_data_source", types.StringValue("01TELEMETRY"))),
		},
		{
			name:   "organization with an ID",
			grants: set(grant("organization", types.StringValue("01ORG"))),
			errors: []string{"Organization grant names an ID"},
		},
		{
			name:   "resource without an ID",
			grants: set(grant("telemetry_data_source", types.StringNull())),
			errors: []string{"Grant has no resource ID"},
		},
		{
			name:   "an ID still unknown",
			grants: set(grant("telemetry_data_source", types.StringUnknown())),
		},
		{
			name:   "grants still unknown",
			grants: types.SetUnknown(types.ObjectType{AttrTypes: AgentAccessGrantAttrTypes}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			ValidateAgentAccessGrants(context.Background(), tc.grants, path.Root("grants"), &diags)

			summaries := lo.Map(diags.Errors(), func(d diag.Diagnostic, _ int) string { return d.Summary() })
			assert.ElementsMatch(t, tc.errors, summaries)
		})
	}
}
