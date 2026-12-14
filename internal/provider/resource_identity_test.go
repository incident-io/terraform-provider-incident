package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestResourceIdentity(t *testing.T) {
	for _, tc := range resourceIdentityCases() {
		t.Run(tc.name, func(t *testing.T) {
			testResourceIdentity(t, tc)
		})
	}
}

// An import block that names the identity imports through Terraform itself, and plans no
// change against config matching what the API holds.
func TestResourceIdentityImportBlock(t *testing.T) {
	for _, tc := range resourceIdentityCases() {
		t.Run(tc.name, func(t *testing.T) {
			testResourceIdentityImportBlock(t, tc)
		})
	}
}

func resourceIdentityCases() []resourceIdentityCase {
	return []resourceIdentityCase{
		{
			name:     "alert rules",
			resource: &IncidentAlertRulesResource{},
			id:       "01RULES",
			showPath: "/v3/alert_rules/01RULES",
			show: client.AlertRulesShowResultV3{AlertRuleSet: client.AlertRuleSetV3{
				Id: "01RULES", Kind: client.AlertRuleSetV3KindRequired, Version: 1,
				Blocks: []client.AlertRuleBlockV3{}, Expressions: []client.ExpressionPayloadV3{},
			}},
			address: "incident_alert_rules.test",
			config: `
resource "incident_alert_rules" "test" {
  kind = "required"
}`,
		},
		{
			name:     "grouping preference",
			resource: &IncidentAlertGroupingPreferenceResource{},
			id:       "01TEAMPREF",
			showPath: "/v3/alert_grouping_preferences/01TEAMPREF",
			show:     client.AlertGroupingPreferencesShowResultV3{AlertGroupingPreference: groupingPreferencesAPI()[0]},
			address:  "incident_alert_grouping_preference.test",
			config: `
resource "incident_alert_grouping_preference" "test" {
  kind    = "team"
  team_id = "01TEAM"
  default = { settings = { enabled = false, ai_enabled = false } }
}`,
		},
	}
}

type resourceIdentityCase struct {
	name     string
	resource identityResource
	id       string
	showPath string
	show     any
	address  string
	config   string
}

type identityResource interface {
	resource.ResourceWithImportState
	resource.ResourceWithIdentity
	resource.ResourceWithConfigure
}

// testResourceIdentity imports by ID and by identity, then refreshes the imported state with
// no identity, as Terraform does for state written before the resource had one.
func testResourceIdentity(t *testing.T, tc resourceIdentityCase) {
	ctx := t.Context()
	url, claimedIDs := startFakeShowAndClaimAPI(t, tc.showPath, tc.show)
	api, err := client.New(ctx, "test-key", url, "test")
	require.NoError(t, err)
	tc.resource.Configure(ctx, resource.ConfigureRequest{
		ProviderData: &IncidentProviderData{Client: api, MarkImportedAsManaged: true},
	}, &resource.ConfigureResponse{})
	s := declaredResourceSchema(ctx, tc.resource)

	for name, req := range map[string]resource.ImportStateRequest{
		"import by ID":       {ID: tc.id},
		"import by identity": {Identity: testIdentity(ctx, tc.id)},
	} {
		t.Run(name, func(t *testing.T) {
			*claimedIDs = nil
			importResp := resource.ImportStateResponse{
				State:    tfsdk.State{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(ctx), nil)},
				Identity: testIdentity(ctx, identityID(ctx, t, req.Identity)),
			}
			tc.resource.ImportState(ctx, req, &importResp)
			require.False(t, importResp.Diagnostics.HasError(), "%v", importResp.Diagnostics)

			var stateID types.String
			require.False(t, importResp.State.GetAttribute(ctx, path.Root("id"), &stateID).HasError())
			assert.Equal(t, tc.id, stateID.ValueString())
			assert.Equal(t, tc.id, identityID(ctx, t, importResp.Identity))
			assert.Equal(t, []string{tc.id}, *claimedIDs)

			readResp := resource.ReadResponse{State: importResp.State, Identity: testIdentity(ctx, "")}
			tc.resource.Read(ctx, resource.ReadRequest{State: importResp.State, Identity: testIdentity(ctx, "")}, &readResp)
			require.False(t, readResp.Diagnostics.HasError(), "%v", readResp.Diagnostics)
			assert.Equal(t, tc.id, identityID(ctx, t, readResp.Identity))
		})
	}
}

func testResourceIdentityImportBlock(t *testing.T, tc resourceIdentityCase) {
	url, claimedIDs := startFakeShowAndClaimAPI(t, tc.showPath, tc.show)
	t.Setenv("INCIDENT_ENDPOINT", url)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	tfresource.Test(t, tfresource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_12_0)},
		Steps: []tfresource.TestStep{{
			Config: tc.config + fmt.Sprintf(`
import {
  to       = %s
  identity = { id = %q }
}`, tc.address, tc.id),
			ConfigPlanChecks: tfresource.ConfigPlanChecks{
				PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(tc.address, plancheck.ResourceActionNoop)},
			},
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectIdentity(tc.address, map[string]knownvalue.Check{"id": knownvalue.StringExact(tc.id)}),
			},
		}},
	})
	assert.Equal(t, []string{tc.id}, *claimedIDs)
}

// testIdentity is an identity holding id, or a null one for an empty id.
func testIdentity(ctx context.Context, id string) *tfsdk.ResourceIdentity {
	typ := idIdentitySchema.Type().TerraformType(ctx)
	if id == "" {
		return &tfsdk.ResourceIdentity{Schema: idIdentitySchema, Raw: tftypes.NewValue(typ, nil)}
	}

	return &tfsdk.ResourceIdentity{Schema: idIdentitySchema, Raw: tftypes.NewValue(typ, map[string]tftypes.Value{
		"id": tftypes.NewValue(tftypes.String, id),
	})}
}

// identityID is the ID an identity holds, or empty for a nil or null one.
func identityID(ctx context.Context, t *testing.T, identity *tfsdk.ResourceIdentity) string {
	t.Helper()

	if identity == nil || identity.Raw.IsNull() {
		return ""
	}
	var id types.String
	require.False(t, identity.GetAttribute(ctx, path.Root("id"), &id).HasError())

	return id.ValueString()
}

// startFakeShowAndClaimAPI serves body at showPath, accepts a delete there, and records the
// IDs claimed as managed.
func startFakeShowAndClaimAPI(t *testing.T, showPath string, body any) (string, *[]string) {
	t.Helper()

	claimedIDs := []string{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+showPath, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(t, w, body)
	})
	mux.HandleFunc("DELETE "+showPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v2/managed_resources", func(w http.ResponseWriter, r *http.Request) {
		var payload client.ManagedResourcesV2CreateManagedResourceJSONRequestBody
		raw, _ := io.ReadAll(r.Body)
		require.NoError(t, json.Unmarshal(raw, &payload))
		claimedIDs = append(claimedIDs, payload.ResourceId)
		writeJSON(t, w, map[string]any{"managed_resource": map[string]any{
			"id": "01MANAGED", "resource_type": payload.ResourceType, "resource_id": payload.ResourceId, "annotations": map[string]string{},
		}})
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server.URL, &claimedIDs
}
