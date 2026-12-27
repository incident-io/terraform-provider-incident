package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// TestIncidentAgentPrincipalDataSource checks an agent principal made in the dashboard is
// found by ID, with no name, and that its principal can name it in a grant.
func TestIncidentAgentPrincipalDataSource(t *testing.T) {
	_, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "incident_agent_principal" "test" {
  id = "01DASHBOARDAGENT"
}

resource "incident_access_grant" "test" {
  principal  = data.incident_agent_principal.test.principal
  resource   = { type = "organization" }
  privileges = ["incidents.view"]
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "kind", "workflows"),
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "source", "dashboard"),
					resource.TestCheckNoResourceAttr("data.incident_agent_principal.test", "name"),
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "principal.type", "agent_principal"),
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "principal.id", "01DASHBOARDAGENT"),
					resource.TestCheckResourceAttr("incident_access_grant.test", "principal.type", "agent_principal"),
					resource.TestCheckResourceAttr("incident_access_grant.test", "principal.id", "01DASHBOARDAGENT"),
				),
			},
		},
	})
}
