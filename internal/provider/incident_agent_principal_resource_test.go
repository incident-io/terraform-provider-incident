package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func agentPrincipalFakeConfig(name, kind string) string {
	return fmt.Sprintf(`
resource "incident_agent_principal" "test" {
  name = %q
  kind = %q
}

resource "incident_access_grant" "test" {
  principal  = incident_agent_principal.test.principal
  resource   = { type = "organization" }
  privileges = ["incidents.view"]
}
`, name, kind)
}

// TestIncidentAgentPrincipalResource covers an agent principal made through the API: created
// and claimed, granted access, renamed in place, imported, and destroyed.
func TestIncidentAgentPrincipalResource(t *testing.T) {
	fake, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      agentPrincipalFakeConfig("Deploys", "investigations"),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`value must be one of: \["workflows"\]`),
			},
			{
				Config: agentPrincipalFakeConfig("Deploys", "workflows"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_agent_principal.test", "id", "01AGENTPRINCIPAL2"),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "name", "Deploys"),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "kind", "workflows"),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "principal.type", "agent_principal"),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "principal.id", "01AGENTPRINCIPAL2"),
					resource.TestCheckResourceAttr("incident_access_grant.test", "principal.type", "agent_principal"),
					resource.TestCheckResourceAttr("incident_access_grant.test", "principal.id", "01AGENTPRINCIPAL2"),
					func(*terraform.State) error {
						fake.mu.Lock()
						defer fake.mu.Unlock()
						if len(fake.claims["01AGENTPRINCIPAL2"]) == 0 {
							return fmt.Errorf("agent principal was not claimed for Terraform")
						}
						return nil
					},
				),
			},
			{
				// A rename is an update, not a replacement.
				Config: agentPrincipalFakeConfig("Deploy workflows", "workflows"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("incident_agent_principal.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("incident_agent_principal.test", "name", "Deploy workflows"),
			},
			{
				ResourceName:            "incident_agent_principal.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"unlock_in_dashboard"},
			},
		},
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()
			if _, ok := fake.agentPrincipals["01AGENTPRINCIPAL2"]; ok {
				return fmt.Errorf("agent principal was not deleted")
			}
			return nil
		},
	})
}

// TestIncidentAgentPrincipalResourceRefusesDashboardImport checks an agent principal made in
// the dashboard can't be imported, since the API won't rename or delete it.
func TestIncidentAgentPrincipalResourceRefusesDashboardImport(t *testing.T) {
	_, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "incident_agent_principal" "test" {
  name = "Default"
  kind = "workflows"
}
`,
				ResourceName:  "incident_agent_principal.test",
				ImportState:   true,
				ImportStateId: "01DASHBOARDAGENT",
				ExpectError:   regexp.MustCompile(`was made in the dashboard`),
			},
		},
	})
}

// TestIncidentAgentPrincipalResourceGoneFromAPI checks an agent principal deleted outside
// Terraform is planned for creation again rather than failing the refresh.
func TestIncidentAgentPrincipalResourceGoneFromAPI(t *testing.T) {
	fake, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	config := `
resource "incident_agent_principal" "test" {
  name = "Deploys"
  kind = "workflows"
}
`
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{Config: config},
			{
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()
					delete(fake.agentPrincipals, "01AGENTPRINCIPAL2")
				},
				Config:             config,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccIncidentAgentPrincipalResource covers an agent principal made through the API:
// created, granted access, looked up, renamed and imported.
func TestAccIncidentAgentPrincipalResource(t *testing.T) {
	skipUnlessAccessGroups(t)

	name := StableSuffix("Terraform agent principal")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccIncidentAgentPrincipalConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_agent_principal.test", "name", name),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "kind", "workflows"),
					resource.TestCheckResourceAttr("incident_agent_principal.test", "principal.type", "agent_principal"),
					resource.TestCheckResourceAttrPair(
						"incident_agent_principal.test", "principal.id",
						"incident_agent_principal.test", "id",
					),
					resource.TestCheckResourceAttrPair(
						"incident_access_grant.test", "principal.id",
						"incident_agent_principal.test", "id",
					),
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "source", "api"),
					resource.TestCheckResourceAttr("data.incident_agent_principal.test", "name", name),
				),
			},
			{
				Config: testAccIncidentAgentPrincipalConfig(name + " renamed"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("incident_agent_principal.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.TestCheckResourceAttr("incident_agent_principal.test", "name", name+" renamed"),
			},
			{
				ResourceName:            "incident_agent_principal.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"unlock_in_dashboard"},
			},
		},
	})
}

func testAccIncidentAgentPrincipalConfig(name string) string {
	return fmt.Sprintf(`
resource "incident_agent_principal" "test" {
  name = %q
  kind = "workflows"
}

resource "incident_access_grant" "test" {
  principal  = incident_agent_principal.test.principal
  resource   = { type = "organization" }
  privileges = ["code.view"]
}

data "incident_agent_principal" "test" {
  id = incident_agent_principal.test.id
}
`, name)
}
