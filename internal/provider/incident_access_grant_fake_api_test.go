package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// fakeAccessGrantsAPI is an in-memory stand-in for the public access groups and grants
// API. Like the real one it:
//
//   - lists privileges with their aliases
//   - refuses, with a 422 and no change, to destroy a base group's organization grant
//   - records every managed-resource claim, so a test can see a grant handed back
//   - serves agent principals, so a grant can name one
type fakeAccessGrantsAPI struct {
	t *testing.T

	mu              sync.Mutex
	groups          map[string]client.AccessGroupV2
	agentPrincipals map[string]client.AgentPrincipalV2
	grants          map[string]client.AccessGrantV2
	baseGroups      map[string]bool
	claims          map[string]map[string]string
	privilegeLists  int
}

func startFakeAccessGrantsAPI(t *testing.T) (*fakeAccessGrantsAPI, string) {
	t.Helper()

	fake := &fakeAccessGrantsAPI{
		t:          t,
		groups:     map[string]client.AccessGroupV2{},
		grants:     map[string]client.AccessGrantV2{},
		baseGroups: map[string]bool{"01STANDARD": true},
		claims:     map[string]map[string]string{},
		agentPrincipals: map[string]client.AgentPrincipalV2{
			// Made in the dashboard, so it has no name.
			"01DASHBOARDAGENT": {
				Id:        "01DASHBOARDAGENT",
				Kind:      lo.ToPtr(client.AgentPrincipalV2KindWorkflows),
				Source:    client.AgentPrincipalV2SourceDashboard,
				Principal: client.AccessGrantPrincipalV2{Type: client.AccessGrantPrincipalV2TypeAgentPrincipal, Id: "01DASHBOARDAGENT"},
			},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v2/access_permissions", fake.listPrivileges)
	mux.HandleFunc("POST /v2/access_groups", fake.createGroup)
	mux.HandleFunc("GET /v2/access_groups/{id}", fake.showGroup)
	mux.HandleFunc("PUT /v2/access_groups/{id}", fake.updateGroup)
	mux.HandleFunc("DELETE /v2/access_groups/{id}", fake.destroyGroup)
	mux.HandleFunc("POST /v2/access_grants", fake.create)
	mux.HandleFunc("GET /v2/access_grants/{id}", fake.show)
	mux.HandleFunc("PUT /v2/access_grants/{id}", fake.update)
	mux.HandleFunc("DELETE /v2/access_grants/{id}", fake.destroy)
	mux.HandleFunc("POST /v2/managed_resources", fake.claim)
	mux.HandleFunc("POST /v2/agent_principals", fake.createAgentPrincipal)
	mux.HandleFunc("GET /v2/agent_principals/{id}", fake.showAgentPrincipal)
	mux.HandleFunc("PUT /v2/agent_principals/{id}", fake.updateAgentPrincipal)
	mux.HandleFunc("DELETE /v2/agent_principals/{id}", fake.destroyAgentPrincipal)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return fake, server.URL
}

func (f *fakeAccessGrantsAPI) listPrivileges(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.privilegeLists++

	writeJSON(f.t, w, client.AccessPermissionsListResultV2{AccessPermissions: []client.AccessPermissionV2{
		{Name: "incidents.view", Label: "View incidents", Aliases: []string{"incidents.read"}},
		{Name: "schedules.create", Label: "Create schedules", Aliases: []string{}},
		{Name: "telemetry.view", Label: "View telemetry", Aliases: []string{}},
	}})
}

func (f *fakeAccessGrantsAPI) createGroup(w http.ResponseWriter, r *http.Request) {
	var payload client.AccessGroupsCreatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	group := client.AccessGroupV2{
		Id:          fmt.Sprintf("01GROUP%d", len(f.groups)+1),
		Name:        payload.Name,
		Description: payload.Description,
		Slug:        lo.FromPtrOr(payload.Slug, fmt.Sprintf("group-%d", len(f.groups)+1)),
		Type:        client.AccessGroupV2TypeCustom,
	}
	f.groups[group.Id] = group
	writeJSONStatus(f.t, w, http.StatusCreated, client.AccessGroupsCreateResultV2{AccessGroup: group})
}

func (f *fakeAccessGrantsAPI) showGroup(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	group, ok := f.groups[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "access group")
		return
	}
	writeJSON(f.t, w, client.AccessGroupsShowResultV2{AccessGroup: group})
}

func (f *fakeAccessGrantsAPI) updateGroup(w http.ResponseWriter, r *http.Request) {
	var payload client.AccessGroupsUpdatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	group, ok := f.groups[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "access group")
		return
	}
	group.Name = payload.Name
	group.Description = payload.Description
	f.groups[group.Id] = group
	writeJSON(f.t, w, client.AccessGroupsUpdateResultV2{AccessGroup: group})
}

func (f *fakeAccessGrantsAPI) destroyGroup(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.groups[r.PathValue("id")]; !ok {
		writeNotFound(w, "access group")
		return
	}
	delete(f.groups, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeAccessGrantsAPI) create(w http.ResponseWriter, r *http.Request) {
	var payload client.AccessGrantsCreatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	grant := client.AccessGrantV2{
		Id:          fmt.Sprintf("01GRANT%d", len(f.grants)+1),
		Principal:   payload.Principal,
		Resource:    payload.Resource,
		Permissions: payload.Permissions,
	}
	f.grants[grant.Id] = grant
	writeJSON(f.t, w, client.AccessGrantsCreateResultV2{AccessGrant: grant})
}

func (f *fakeAccessGrantsAPI) show(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	grant, ok := f.grants[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "access grant")
		return
	}
	writeJSON(f.t, w, client.AccessGrantsShowResultV2{AccessGrant: grant})
}

func (f *fakeAccessGrantsAPI) update(w http.ResponseWriter, r *http.Request) {
	var payload client.AccessGrantsUpdatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	grant, ok := f.grants[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "access grant")
		return
	}
	grant.Permissions = payload.Permissions
	f.grants[grant.Id] = grant
	writeJSON(f.t, w, client.AccessGrantsUpdateResultV2{AccessGrant: grant})
}

func (f *fakeAccessGrantsAPI) destroy(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	grant, ok := f.grants[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "access grant")
		return
	}
	if grant.Resource.Type == client.AccessGrantResourceV2TypeOrganization && f.baseGroups[grant.Principal.Id] {
		// The field and message core's accessgrants.Destroy returns.
		writeValidationError(w, "principal", "Base groups always keep their privileges: update them instead of removing them")
		return
	}
	delete(f.grants, grant.Id)
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeAccessGrantsAPI) claim(w http.ResponseWriter, r *http.Request) {
	var payload client.ManagedResourcesCreateManagedResourcePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.claims[payload.ResourceId] = payload.Annotations
	writeJSON(f.t, w, client.ManagedResourcesCreateManagedResourceResultV2{ManagedResource: client.ManagedResourceV2{
		ResourceId:   payload.ResourceId,
		ResourceType: client.ManagedResourceV2ResourceType(payload.ResourceType),
		Annotations:  payload.Annotations,
	}})
}

func (f *fakeAccessGrantsAPI) showAgentPrincipal(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	principal, ok := f.agentPrincipals[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "agent principal")
		return
	}
	writeJSON(f.t, w, client.AgentPrincipalsShowResultV2{AgentPrincipal: principal})
}

func (f *fakeAccessGrantsAPI) createAgentPrincipal(w http.ResponseWriter, r *http.Request) {
	var payload client.AgentPrincipalsCreatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	id := fmt.Sprintf("01AGENTPRINCIPAL%d", len(f.agentPrincipals)+1)
	principal := client.AgentPrincipalV2{
		Id:        id,
		Name:      lo.ToPtr(payload.Name),
		Kind:      lo.ToPtr(client.AgentPrincipalV2Kind(payload.Kind)),
		Source:    client.AgentPrincipalV2SourceApi,
		Principal: client.AccessGrantPrincipalV2{Type: client.AccessGrantPrincipalV2TypeAgentPrincipal, Id: id},
	}
	f.agentPrincipals[id] = principal
	writeJSONStatus(f.t, w, http.StatusCreated, client.AgentPrincipalsCreateResultV2{AgentPrincipal: principal})
}

func (f *fakeAccessGrantsAPI) updateAgentPrincipal(w http.ResponseWriter, r *http.Request) {
	var payload client.AgentPrincipalsUpdatePayloadV2
	if !decodeJSON(w, r, &payload) {
		return
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	principal, ok := f.agentPrincipals[r.PathValue("id")]
	if !ok {
		writeNotFound(w, "agent principal")
		return
	}
	principal.Name = lo.ToPtr(payload.Name)
	f.agentPrincipals[principal.Id] = principal
	writeJSON(f.t, w, client.AgentPrincipalsUpdateResultV2{AgentPrincipal: principal})
}

func (f *fakeAccessGrantsAPI) destroyAgentPrincipal(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.agentPrincipals[r.PathValue("id")]; !ok {
		writeNotFound(w, "agent principal")
		return
	}
	delete(f.agentPrincipals, r.PathValue("id"))
	w.WriteHeader(http.StatusNoContent)
}

func accessGrantFakeConfig(principalID string, privileges string) string {
	return fmt.Sprintf(`
resource "incident_access_grant" "test" {
  principal  = { type = "access_group", id = %q }
  resource   = { type = "organization" }
  privileges = %s
}
`, principalID, privileges)
}

// TestIncidentAccessGrantResourceChecksPrivileges checks the plan fails on a privilege
// that is neither a name nor an alias, and accepts an alias.
func TestIncidentAccessGrantResourceChecksPrivileges(t *testing.T) {
	_, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	twoGrants := `
resource "incident_access_grant" "a" {
  principal  = { type = "access_group", id = "01GROUPA" }
  resource   = { type = "organization" }
  privileges = ["incidents.read", "schedules.create"]
}

resource "incident_access_grant" "b" {
  principal  = { type = "access_group", id = "01GROUPB" }
  resource   = { type = "telemetry_data_source", id = "01SOURCE" }
  privileges = ["telemetry.view"]
}
`

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      accessGrantFakeConfig("01GROUPA", `["incidents.veiw"]`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`"incidents.veiw" is not the name or alias of an access privilege`),
			},
			{
				Config:             twoGrants,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// TestAccessPrivilegeCatalogListsOnce checks every grant in a run shares one listing,
// even when they ask at the same moment.
func TestAccessPrivilegeCatalogListsOnce(t *testing.T) {
	fake, url := startFakeAccessGrantsAPI(t)
	apiClient, err := client.NewClientWithResponses(url)
	if err != nil {
		t.Fatal(err)
	}

	catalog := &accessPrivilegeCatalog{}
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			names, err := catalog.load(context.Background(), apiClient)
			if err != nil {
				t.Error(err)
				return
			}
			if _, ok := names["incidents.read"]; !ok {
				t.Error("catalog is missing the alias incidents.read")
			}
		}()
	}
	wg.Wait()

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.privilegeLists != 1 {
		t.Errorf("listed privileges %d times, want 1", fake.privilegeLists)
	}
}

// TestIncidentAccessGrantResourceLeavesBaseGroupGrant checks destroying a base group's
// organization grant, which the API refuses with a 422, succeeds by handing the grant
// back to the dashboard and leaving it in place.
func TestIncidentAccessGrantResourceLeavesBaseGroupGrant(t *testing.T) {
	fake, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accessGrantFakeConfig("01STANDARD", `["incidents.view"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_access_grant.test", "id", "01GRANT1"),
					func(*terraform.State) error {
						fake.mu.Lock()
						defer fake.mu.Unlock()
						if len(fake.claims["01GRANT1"]) == 0 {
							return fmt.Errorf("grant was not claimed for Terraform")
						}
						return nil
					},
				),
			},
		},
		CheckDestroy: func(*terraform.State) error {
			fake.mu.Lock()
			defer fake.mu.Unlock()

			if _, ok := fake.grants["01GRANT1"]; !ok {
				return fmt.Errorf("base group grant was removed")
			}
			if annotations, ok := fake.claims["01GRANT1"]; !ok || len(annotations) != 0 {
				return fmt.Errorf("grant was not handed back to the dashboard: annotations %v", annotations)
			}
			return nil
		},
	})
}

func accessGroupPrincipalFakeConfig(name string) string {
	return fmt.Sprintf(`
resource "incident_access_group" "test" {
  name = %q
}

resource "incident_access_grant" "test" {
  principal  = incident_access_group.test.principal
  resource   = { type = "organization" }
  privileges = ["incidents.view"]
}

data "incident_access_group" "test" {
  id = incident_access_group.test.id
}
`, name)
}

// TestIncidentAccessGroupPrincipal checks a grant can take its principal straight from
// an access group, and that renaming the group leaves the grant alone.
func TestIncidentAccessGroupPrincipal(t *testing.T) {
	_, url := startFakeAccessGrantsAPI(t)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: accessGroupPrincipalFakeConfig("Platform"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_access_group.test", "principal.type", "access_group"),
					resource.TestCheckResourceAttrPair(
						"incident_access_group.test", "principal.id",
						"incident_access_group.test", "id",
					),
					resource.TestCheckResourceAttr("incident_access_grant.test", "principal.type", "access_group"),
					resource.TestCheckResourceAttrPair(
						"incident_access_grant.test", "principal.id",
						"incident_access_group.test", "id",
					),
					resource.TestCheckResourceAttr("data.incident_access_group.test", "principal.type", "access_group"),
					resource.TestCheckResourceAttrPair(
						"data.incident_access_group.test", "principal.id",
						"incident_access_group.test", "id",
					),
				),
			},
			{
				Config: accessGroupPrincipalFakeConfig("Platform engineers"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("incident_access_group.test", plancheck.ResourceActionUpdate),
						plancheck.ExpectResourceAction("incident_access_grant.test", plancheck.ResourceActionNoop),
					},
				},
			},
		},
	})
}
