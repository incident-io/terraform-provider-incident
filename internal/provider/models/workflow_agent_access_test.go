package models

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestWorkflowAgentAccessToState(t *testing.T) {
	grantType := types.ObjectType{AttrTypes: agentGrantAttrTypes}
	noGrants := types.ObjectValueMust(WorkflowAgentAccessAttrTypes, map[string]attr.Value{
		"grants": types.SetValueMust(grantType, []attr.Value{}),
	})
	organizationAccess := &client.WorkflowAgentAccessV2{Grants: []client.WorkflowAgentGrantV2{{
		Resource:   client.WorkflowAgentGrantResourceV2{Type: AgentGrantResourceOrganization},
		Privileges: []string{"incidents.view", "chatbots.use"},
	}}}

	for _, tc := range []struct {
		name       string
		access     *client.WorkflowAgentAccessV2
		planned    types.Object
		wantNull   bool
		wantGrants int
	}{
		{
			name:     "absent stays null when the config left it out",
			planned:  types.ObjectUnknown(WorkflowAgentAccessAttrTypes),
			wantNull: true,
		},
		{
			name:       "no grants stay empty when the config asked for none",
			planned:    noGrants,
			wantGrants: 0,
		},
		{
			name:       "grants from the API reach state",
			access:     organizationAccess,
			planned:    types.ObjectNull(WorkflowAgentAccessAttrTypes),
			wantGrants: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := WorkflowAgentAccessToState(tc.access, tc.planned)
			if got.IsNull() != tc.wantNull {
				t.Fatalf("null = %v, want %v", got.IsNull(), tc.wantNull)
			}
			if tc.wantNull {
				return
			}
			grants, ok := got.Attributes()["grants"].(types.Set)
			if !ok {
				t.Fatalf("grants is not a set")
			}
			if len(grants.Elements()) != tc.wantGrants {
				t.Fatalf("grants = %d, want %d", len(grants.Elements()), tc.wantGrants)
			}
		})
	}
}

func TestWorkflowAgentAccessToPayload(t *testing.T) {
	ctx := context.Background()

	t.Run("left out sends nothing", func(t *testing.T) {
		payload, diags := WorkflowAgentAccessToPayload(ctx, types.ObjectNull(WorkflowAgentAccessAttrTypes))
		if diags.HasError() || payload != nil {
			t.Fatalf("payload = %v, diags = %v", payload, diags)
		}
	})

	t.Run("round-trips the API's grants, with no organization ID", func(t *testing.T) {
		state := WorkflowAgentAccessToState(&client.WorkflowAgentAccessV2{Grants: []client.WorkflowAgentGrantV2{
			{
				Resource:   client.WorkflowAgentGrantResourceV2{Type: AgentGrantResourceOrganization},
				Privileges: []string{"chatbots.use"},
			},
			{
				Resource:   client.WorkflowAgentGrantResourceV2{Type: "catalog_type", Id: lo.ToPtr("01CATALOG")},
				Privileges: []string{"catalog_entries.view"},
			},
		}}, types.ObjectNull(WorkflowAgentAccessAttrTypes))

		payload, diags := WorkflowAgentAccessToPayload(ctx, state)
		if diags.HasError() {
			t.Fatalf("diags = %v", diags)
		}
		grants := lo.FromPtr(payload.Grants)
		if len(grants) != 2 {
			t.Fatalf("grants = %d, want 2", len(grants))
		}
		byType := lo.KeyBy(grants, func(grant client.WorkflowAgentGrantV2) string { return string(grant.Resource.Type) })
		if byType[AgentGrantResourceOrganization].Resource.Id != nil {
			t.Fatalf("organization grant has an ID")
		}
		if lo.FromPtr(byType["catalog_type"].Resource.Id) != "01CATALOG" {
			t.Fatalf("catalog_type grant lost its ID")
		}
	})

	t.Run("no grants sends an empty list", func(t *testing.T) {
		noGrants := types.ObjectValueMust(WorkflowAgentAccessAttrTypes, map[string]attr.Value{
			"grants": types.SetValueMust(types.ObjectType{AttrTypes: agentGrantAttrTypes}, []attr.Value{}),
		})
		payload, diags := WorkflowAgentAccessToPayload(ctx, noGrants)
		if diags.HasError() || payload == nil || payload.Grants == nil || len(*payload.Grants) != 0 {
			t.Fatalf("payload = %v, diags = %v", payload, diags)
		}
	})
}
