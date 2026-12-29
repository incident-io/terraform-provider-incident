package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// TestWorkflowBuildModelAgentPrincipalID checks how agent_principal_id reaches state. The
// API leaves it out once the agent principal is detached, which is what "" asks for, so a
// planned "" is kept rather than reported as an inconsistent result.
func TestWorkflowBuildModelAgentPrincipalID(t *testing.T) {
	r := &IncidentWorkflowResource{}

	for _, tc := range []struct {
		name  string
		api   *string
		prior *types.String
		want  types.String
	}{
		{name: "attached", api: lo.ToPtr("01AGENT"), prior: lo.ToPtr(types.StringNull()), want: types.StringValue("01AGENT")},
		{name: "attached in the dashboard, left out of config", api: lo.ToPtr("01AGENT"), prior: nil, want: types.StringValue("01AGENT")},
		{name: "none, left out of config", api: nil, prior: lo.ToPtr(types.StringNull()), want: types.StringNull()},
		{name: "detached with an empty string", api: nil, prior: lo.ToPtr(types.StringValue("")), want: types.StringValue("")},
		{name: "detached outside Terraform", api: nil, prior: lo.ToPtr(types.StringValue("01AGENT")), want: types.StringNull()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workflow := client.WorkflowV2{AgentPrincipalId: tc.api}

			var prior *IncidentWorkflowResourceModel
			if tc.prior != nil {
				prior = &IncidentWorkflowResourceModel{AgentPrincipalID: *tc.prior}
			}

			got := r.buildModel(workflow, prior).AgentPrincipalID
			if !got.Equal(tc.want) {
				t.Errorf("agent_principal_id = %s, want %s", got, tc.want)
			}
		})
	}
}
