package provider

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// accessGrantResourceCases are the resource types a grant can name besides the organization.
// Each needs a real resource in the organization the tests run against, so each runs only
// when its environment variable holds that resource's ID. The privilege is one core allows
// on that type.
var accessGrantResourceCases = []struct {
	resourceType string
	envVar       string
	privilege    string
}{
	{"telemetry_data_source", "TF_ACC_ACCESS_TELEMETRY_DATA_SOURCE_ID", "telemetry.view"},
	{"connector", "TF_ACC_ACCESS_CONNECTOR_ID", "read_connector_tools.use"},
	{"connector_tool", "TF_ACC_ACCESS_CONNECTOR_TOOL_ID", "read_connector_tools.use"},
	{"code_repository", "TF_ACC_ACCESS_CODE_REPOSITORY_ID", "code.view"},
	{"github_organisation", "TF_ACC_ACCESS_GITHUB_ORGANISATION_ID", "code.view"},
	{"gitlab_group", "TF_ACC_ACCESS_GITLAB_GROUP_ID", "code.view"},
	{"document_set", "TF_ACC_ACCESS_DOCUMENT_SET_ID", "documents.view"},
}

// TestAccIncidentAccessGrantResourceOnResource covers a grant on one resource for each
// resource type whose fixture is set: created, read back with the type and ID as written,
// and imported.
func TestAccIncidentAccessGrantResourceOnResource(t *testing.T) {
	skipUnlessAccessGroups(t)

	for _, tc := range accessGrantResourceCases {
		t.Run(tc.resourceType, func(t *testing.T) {
			resourceID := os.Getenv(tc.envVar)
			if resourceID == "" {
				t.Skipf("No %s environment variable set, skipping", tc.envVar)
			}

			name := StableSuffix("Terraform access grant " + tc.resourceType)

			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { testAccPreCheck(t) },
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{
					{
						Config: testAccIncidentAccessGrantOnResourceConfig(name, tc.resourceType, resourceID, tc.privilege),
						Check: resource.ComposeAggregateTestCheckFunc(
							resource.TestCheckResourceAttrPair(
								"incident_access_grant.test", "principal.id",
								"incident_access_group.test", "id",
							),
							resource.TestCheckResourceAttr("incident_access_grant.test", "resource.type", tc.resourceType),
							resource.TestCheckResourceAttr("incident_access_grant.test", "resource.id", resourceID),
							resource.TestCheckResourceAttr("incident_access_grant.test", "privileges.#", "1"),
							resource.TestCheckTypeSetElemAttr("incident_access_grant.test", "privileges.*", tc.privilege),
						),
					},
					{
						ResourceName:            "incident_access_grant.test",
						ImportState:             true,
						ImportStateVerify:       true,
						ImportStateVerifyIgnore: []string{"unlock_in_dashboard"},
					},
				},
			})
		})
	}
}

func testAccIncidentAccessGrantOnResourceConfig(groupName, resourceType, resourceID, privilege string) string {
	return fmt.Sprintf(`
resource "incident_access_group" "test" {
  name = %q
}

resource "incident_access_grant" "test" {
  principal = {
    type = "access_group"
    id   = incident_access_group.test.id
  }
  resource = {
    type = %q
    id   = %q
  }
  privileges = [%q]
}
`, groupName, resourceType, resourceID, privilege)
}

// TestIncidentAccessGrantResourceValidation checks the plan fails, before any call to the
// API, on a resource ID where there must be none or none where there must be one.
func TestIncidentAccessGrantResourceValidation(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	t.Setenv("INCIDENT_ENDPOINT", server.URL)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	grantConfig := func(principalType, grantResource string) string {
		return fmt.Sprintf(`
resource "incident_access_grant" "test" {
  principal  = { type = %q, id = "01GROUP" }
  resource   = %s
  privileges = ["telemetry.view"]
}
`, principalType, grantResource)
	}

	for _, tc := range []struct {
		name   string
		config string
		error  string
	}{
		{
			name:   "organization with an ID",
			config: grantConfig("access_group", `{ type = "organization", id = "01ORG" }`),
			error:  `Organization grant names an ID`,
		},
		{
			name:   "resource without an ID",
			config: grantConfig("access_group", `{ type = "telemetry_data_source" }`),
			error:  `Grant has no resource ID`,
		},
		{
			name:   "unknown resource type",
			config: grantConfig("access_group", `{ type = "workflow", id = "01WORKFLOW" }`),
			error:  `value must be one of`,
		},
		{
			name:   "unknown principal type",
			config: grantConfig("api_key", `{ type = "organization" }`),
			error:  `value must be one of`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      tc.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.error),
				}},
			})
		})
	}
}

// TestIncidentAccessGrantResourceAcceptsEveryPublishedType makes sure the validators take
// every principal and resource type the API publishes, so a config can name any of them.
func TestIncidentAccessGrantResourceAcceptsEveryPublishedType(t *testing.T) {
	principalTypes := enumValues("AccessGrantPrincipalV2", "type")
	for _, principalType := range []string{"access_group", "agent_principal"} {
		if !slices.Contains(principalTypes, principalType) {
			t.Errorf("principal type %s is not published: %v", principalType, principalTypes)
		}
	}

	resourceTypes := enumValues("AccessGrantResourceV2", "type")
	for _, tc := range accessGrantResourceCases {
		if !slices.Contains(resourceTypes, tc.resourceType) {
			t.Errorf("resource type %s is not published: %v", tc.resourceType, resourceTypes)
		}
	}
}
