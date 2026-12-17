package provider

import (
	"cmp"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// fakeAgentsAPI is an in-memory stand-in for the public agents API. Like the real one it:
//
//   - has one agent of each visible kind, and answers 404 for any other kind
//   - refuses an update whose organization grant leaves out a locked privilege
//   - drops grants with no privileges, and returns grants and privileges sorted
type fakeAgentsAPI struct {
	t *testing.T

	mu     sync.Mutex
	agents map[string]*client.AgentV2
}

func startFakeAgentsAPI(t *testing.T) (*fakeAgentsAPI, string) {
	t.Helper()

	fake := &fakeAgentsAPI{t: t, agents: map[string]*client.AgentV2{}}
	for _, kind := range []client.AgentV2Kind{
		client.AgentV2KindInvestigations, client.AgentV2KindCodeReview, client.AgentV2KindRollout, client.AgentV2KindWorkflows,
	} {
		locked := []string{"chatbots.use", "incidents.view"}
		fake.agents[string(kind)] = &client.AgentV2{
			Kind:             kind,
			Name:             string(kind),
			LockedPrivileges: locked,
			Grants: []client.AgentGrantV2{{
				Resource:   client.AgentGrantResourceV2{Type: client.AgentGrantResourceV2TypeOrganization},
				Privileges: locked,
			}},
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/agents", fake.list)
	mux.HandleFunc("GET /v2/agents/{kind}", fake.show)
	mux.HandleFunc("PUT /v2/agents/{kind}/access", fake.updateAccess)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return fake, server.URL
}

func (f *fakeAgentsAPI) list(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	agents := lo.Map(lo.Values(f.agents), func(agent *client.AgentV2, _ int) client.AgentV2 { return *agent })
	slices.SortFunc(agents, func(a, b client.AgentV2) int { return cmp.Compare(a.Kind, b.Kind) })
	writeJSON(f.t, w, client.AgentsListResultV2{Agents: agents})
}

func (f *fakeAgentsAPI) show(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	agent, ok := f.agents[r.PathValue("kind")]
	if !ok {
		writeNotFound(w, "agent")
		return
	}
	writeJSON(f.t, w, client.AgentsShowResultV2{Agent: *agent})
}

func (f *fakeAgentsAPI) updateAccess(w http.ResponseWriter, r *http.Request) {
	var payload client.AgentsUpdateAccessPayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	agent, ok := f.agents[r.PathValue("kind")]
	if !ok {
		writeNotFound(w, "agent")
		return
	}

	orgGrant, _ := lo.Find(payload.Grants, func(grant client.AgentGrantV2) bool {
		return grant.Resource.Type == client.AgentGrantResourceV2TypeOrganization
	})
	if missing, _ := lo.Difference(agent.LockedPrivileges, orgGrant.Privileges); len(missing) > 0 {
		writeValidationError(w, "grants", fmt.Sprintf("The organization grant must include the locked privilege %s.", missing[0]))
		return
	}

	grants := lo.FilterMap(payload.Grants, func(grant client.AgentGrantV2, _ int) (client.AgentGrantV2, bool) {
		privileges := slices.Clone(grant.Privileges)
		slices.Sort(privileges)
		grant.Privileges = privileges
		return grant, len(privileges) > 0
	})
	slices.SortFunc(grants, func(a, b client.AgentGrantV2) int {
		return cmp.Or(
			// The organization, which has no ID, first.
			cmp.Compare(lo.Ternary(a.Resource.Id == nil, 0, 1), lo.Ternary(b.Resource.Id == nil, 0, 1)),
			cmp.Compare(a.Resource.Type, b.Resource.Type),
			cmp.Compare(lo.FromPtr(a.Resource.Id), lo.FromPtr(b.Resource.Id)),
		)
	})
	agent.Grants = grants

	writeJSON(f.t, w, client.AgentsUpdateAccessResultV2{Agent: *agent})
}

func (f *fakeAgentsAPI) grants(kind string) []client.AgentGrantV2 {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.agents[kind].Grants
}

const agentAccessWithTelemetry = `
resource "incident_agent_access" "investigations" {
  kind = "investigations"
  grants = [
    {
      resource   = { type = "organization" }
      privileges = [%s]
    },
    {
      resource   = { type = "telemetry_data_source", id = "01TELEMETRY" }
      privileges = ["telemetry.query"]
    },
  ]
}
`

const agentAccessOrganizationOnly = `
resource "incident_agent_access" "investigations" {
  kind = "investigations"
  grants = [
    {
      resource   = { type = "organization" }
      privileges = [%s]
    },
  ]
}
`

// TestIncidentAgentAccessResourceLifecycle runs the lifecycle against a fake API, so it
// needs no account.
func TestIncidentAgentAccessResourceLifecycle(t *testing.T) {
	fake, url := startFakeAgentsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	address := "incident_agent_access.investigations"
	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(agentAccessWithTelemetry, `"incidents.view", "chatbots.use", "documents.view"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "kind", "investigations"),
					resource.TestCheckResourceAttr(address, "grants.#", "2"),
					resource.TestCheckTypeSetElemNestedAttrs(address, "grants.*", map[string]string{
						"resource.type": "organization",
						"privileges.#":  "3",
					}),
					resource.TestCheckTypeSetElemNestedAttrs(address, "grants.*", map[string]string{
						"resource.type": "telemetry_data_source",
						"resource.id":   "01TELEMETRY",
					}),
				),
			},
			// The API returns privileges sorted, and the config's order isn't, so this checks
			// order never shows as a diff.
			{
				Config:   fmt.Sprintf(agentAccessWithTelemetry, `"documents.view", "chatbots.use", "incidents.view"`),
				PlanOnly: true,
			},
			{
				ResourceName:                         address,
				ImportState:                          true,
				ImportStateId:                        "investigations",
				ImportStateVerify:                    true,
				ImportStateVerifyIdentifierAttribute: "kind",
			},
			{
				Config: fmt.Sprintf(agentAccessOrganizationOnly, `"chatbots.use", "incidents.view"`),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, "grants.#", "1"),
					func(*terraform.State) error {
						if grants := fake.grants("investigations"); len(grants) != 1 {
							return fmt.Errorf("want the telemetry grant removed, the agent holds %d grants", len(grants))
						}
						return nil
					},
				),
			},
			{
				Config:      fmt.Sprintf(agentAccessOrganizationOnly, `"incidents.view"`),
				ExpectError: regexp.MustCompile(`locked privilege chatbots\.use`),
			},
		},
		// Destroy leaves the access in place.
		CheckDestroy: func(*terraform.State) error {
			grants := fake.grants("investigations")
			if len(grants) != 1 || !slices.Equal(grants[0].Privileges, []string{"chatbots.use", "incidents.view"}) {
				return fmt.Errorf("want destroy to leave the agent's access as it was, got %+v", grants)
			}
			return nil
		},
	})
}

func TestIncidentAgentAccessResourceValidation(t *testing.T) {
	_, url := startFakeAgentsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	grantConfig := func(resource, privileges string) string {
		return fmt.Sprintf(`
resource "incident_agent_access" "test" {
  kind   = "investigations"
  grants = [{ resource = %s, privileges = %s }]
}
`, resource, privileges)
	}

	for _, tc := range []struct {
		name   string
		config string
		error  string
	}{
		{
			name:   "organization with an ID",
			config: grantConfig(`{ type = "organization", id = "01ORG" }`, `["incidents.view"]`),
			error:  `Organization grant names an ID`,
		},
		{
			name:   "resource without an ID",
			config: grantConfig(`{ type = "document_set" }`, `["documents.view"]`),
			error:  `Grant has no resource ID`,
		},
		{
			name:   "no privileges",
			config: grantConfig(`{ type = "organization" }`, `[]`),
			error:  `at least 1`,
		},
		{
			name:   "unknown kind",
			config: `resource "incident_agent_access" "test" {` + "\n" + `  kind = "internal"` + "\n" + `  grants = []` + "\n}",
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
