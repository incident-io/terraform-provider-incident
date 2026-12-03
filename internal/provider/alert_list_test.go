package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/querycheck"
	"github.com/hashicorp/terraform-plugin-testing/querycheck/queryfilter"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestAlertList(t *testing.T) {
	for _, tc := range alertListCases() {
		t.Run(tc.name, func(t *testing.T) {
			testAlertList(t, tc)
		})
	}
}

// terraform query lists every item through the provider, each with the state an import
// would give it.
func TestAlertListQuery(t *testing.T) {
	for _, tc := range alertListCases() {
		t.Run(tc.name, func(t *testing.T) {
			testAlertListQuery(t, tc)
		})
	}
}

func alertListCases() []alertListCase {
	team := func(id string) *string { return &id }
	return []alertListCase{
		{
			name:     "alert rules",
			typeName: "incident_alert_rules",
			resource: func() alertListResource { return &IncidentAlertRulesResource{} },
			path:     "/v3/alert_rules",
			key:      "alert_rule_sets",
			items: lo.Map([]client.AlertRuleSetV3{
				{Id: "01REQUIRED", Kind: client.AlertRuleSetV3KindRequired},
				{Id: "01DEFAULT", Kind: client.AlertRuleSetV3KindDefault},
				{Id: "01TEAMA", Kind: client.AlertRuleSetV3KindTeam, TeamId: team("01A")},
				{Id: "01TEAMB", Kind: client.AlertRuleSetV3KindTeam, TeamId: team("01B")},
				{Id: "01TEAMC", Kind: client.AlertRuleSetV3KindTeam, TeamId: team("01C")},
			}, func(set client.AlertRuleSetV3, i int) any {
				set.Version = int64(i + 1)
				set.Blocks, set.Expressions = []client.AlertRuleBlockV3{}, []client.ExpressionPayloadV3{}
				return set
			}),
			displayNames: []string{"required rules", "default rules", "team rules for 01A", "team rules for 01B", "team rules for 01C"},
		},
		{
			name:     "grouping preference",
			typeName: "incident_alert_grouping_preference",
			resource: func() alertListResource { return &IncidentAlertGroupingPreferenceResource{} },
			path:     "/v3/alert_grouping_preferences",
			key:      "alert_grouping_preferences",
			items: lo.Map([]client.AlertGroupingPreferenceV3{
				{Id: "01DEFAULT", Kind: client.AlertGroupingPreferenceV3KindDefault},
				{Id: "01TEAMA", Kind: client.AlertGroupingPreferenceV3KindTeam, TeamId: team("01A")},
				{Id: "01TEAMB", Kind: client.AlertGroupingPreferenceV3KindTeam, TeamId: team("01B")},
			}, func(preference client.AlertGroupingPreferenceV3, i int) any {
				preference.Version = int64(i + 1)
				preference.Default = groupingOffAPI()
				return preference
			}),
			displayNames: []string{"default grouping preference", "grouping preference for team 01A", "grouping preference for team 01B"},
		},
	}
}

type alertListCase struct {
	name         string
	typeName     string
	resource     func() alertListResource
	path         string
	key          string
	items        []any
	displayNames []string
}

type alertListResource interface {
	list.ListResourceWithConfigure
	resource.Resource
}

func testAlertList(t *testing.T, tc alertListCase) {
	ctx := t.Context()
	server, queries := startFakeAlertList(t, tc.path, tc.key, tc.items)
	api, err := client.New(ctx, "test-key", server, "test")
	require.NoError(t, err)
	r := tc.resource()
	r.Configure(ctx, resource.ConfigureRequest{ProviderData: &IncidentProviderData{Client: api}}, &resource.ConfigureResponse{})

	ids := lo.Map(tc.items, func(item any, _ int) string { return alertListField(item, "id") })

	t.Run("every page, with resources", func(t *testing.T) {
		*queries = nil
		results := listAlerts(ctx, t, r, "", "", 100, true)

		assert.Equal(t, ids, lo.Map(results, func(r list.ListResult, _ int) string { return identityID(ctx, t, r.Identity) }))
		assert.Equal(t, tc.displayNames, lo.Map(results, func(r list.ListResult, _ int) string { return r.DisplayName }))
		for i, result := range results {
			var stateID, kind types.String
			require.False(t, result.Resource.GetAttribute(ctx, path.Root("id"), &stateID).HasError())
			require.False(t, result.Resource.GetAttribute(ctx, path.Root("kind"), &kind).HasError())
			assert.Equal(t, ids[i], stateID.ValueString())
			assert.Equal(t, alertListField(tc.items[i], "kind"), kind.ValueString())
		}
		assert.Len(t, *queries, (len(tc.items)+1)/2, "two to a page")
	})

	t.Run("up to the limit, without resources", func(t *testing.T) {
		*queries = nil
		results := listAlerts(ctx, t, r, "", "", 1, false)

		require.Len(t, results, 1)
		assert.Equal(t, ids[0], identityID(ctx, t, results[0].Identity))
		assert.True(t, results[0].Resource.Raw.IsNull())
		assert.Equal(t, []url.Values{{"page_size": {"1"}}}, *queries)
	})

	t.Run("with no limit", func(t *testing.T) {
		*queries = nil
		results := listAlerts(ctx, t, r, "", "", 0, false)

		assert.Equal(t, ids, lo.Map(results, func(r list.ListResult, _ int) string { return identityID(ctx, t, r.Identity) }))
		assert.Equal(t, url.Values{"page_size": {"250"}}, (*queries)[0])
	})

	t.Run("filtered by kind and team", func(t *testing.T) {
		*queries = nil
		results := listAlerts(ctx, t, r, "team", "01B", 100, false)

		require.Len(t, results, 1)
		assert.Equal(t, "01TEAMB", identityID(ctx, t, results[0].Identity))
		assert.Equal(t, []url.Values{{"page_size": {"100"}, "kind": {"team"}, "team_id": {"01B"}}}, *queries)
	})

	t.Run("an API error", func(t *testing.T) {
		broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		t.Cleanup(broken.Close)
		api, err := client.New(ctx, "test-key", broken.URL, "test")
		require.NoError(t, err)
		r := tc.resource()
		r.Configure(ctx, resource.ConfigureRequest{ProviderData: &IncidentProviderData{Client: api}}, &resource.ConfigureResponse{})

		results := listAlerts(ctx, t, r, "", "", 100, false)
		require.Len(t, results, 1)
		assert.True(t, results[0].Diagnostics.HasError())
	})
}

func testAlertListQuery(t *testing.T, tc alertListCase) {
	server, _ := startFakeAlertList(t, tc.path, tc.key, tc.items)
	t.Setenv("INCIDENT_ENDPOINT", server)
	t.Setenv("INCIDENT_API_KEY", "test-key")
	address := tc.typeName + ".all"
	last := len(tc.items) - 1

	tfresource.Test(t, tfresource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks:   []tfversion.TerraformVersionCheck{tfversion.SkipBelow(tfversion.Version1_14_0)},
		Steps: []tfresource.TestStep{{
			Query: true,
			Config: `
provider "incident" {}

list "` + tc.typeName + `" "all" {
  provider         = incident
  include_resource = true
}`,
			QueryResultChecks: []querycheck.QueryResultCheck{
				querycheck.ExpectLength(address, len(tc.items)),
				querycheck.ExpectResourceDisplayName(address,
					queryfilter.ByResourceIdentity(map[string]knownvalue.Check{"id": knownvalue.StringExact(alertListField(tc.items[last], "id"))}),
					knownvalue.StringExact(tc.displayNames[last])),
				querycheck.ExpectResourceKnownValues(address,
					queryfilter.ByResourceIdentity(map[string]knownvalue.Check{"id": knownvalue.StringExact(alertListField(tc.items[last], "id"))}),
					[]querycheck.KnownValueCheck{
						{Path: tfjsonpath.New("kind"), KnownValue: knownvalue.StringExact("team")},
						{Path: tfjsonpath.New("team_id"), KnownValue: knownvalue.StringExact(alertListField(tc.items[last], "team_id"))},
						{Path: tfjsonpath.New("unlock_in_dashboard"), KnownValue: knownvalue.Null()},
					}),
			},
		}},
	})
}

// listAlerts lists as Terraform would, with kind and teamID left out when empty.
func listAlerts(ctx context.Context, t *testing.T, r alertListResource, kind, teamID string, limit int64, includeResource bool) []list.ListResult {
	t.Helper()

	var schemaResp list.ListResourceSchemaResponse
	r.ListResourceConfigSchema(ctx, list.ListResourceSchemaRequest{}, &schemaResp)
	optional := func(v string) tftypes.Value {
		if v == "" {
			return tftypes.NewValue(tftypes.String, nil)
		}
		return tftypes.NewValue(tftypes.String, v)
	}
	config := tfsdk.Config{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
		"kind": optional(kind), "team_id": optional(teamID),
	})}

	var stream list.ListResultsStream
	r.List(ctx, list.ListRequest{
		Config:                 config,
		IncludeResource:        includeResource,
		Limit:                  limit,
		ResourceSchema:         declaredResourceSchema(ctx, r),
		ResourceIdentitySchema: idIdentitySchema,
	}, &stream)

	return slices.Collect(stream.Results)
}

// alertListField reads one field of an API object, as the fake API serves it.
func alertListField(item any, field string) string {
	var fields map[string]any
	raw, _ := json.Marshal(item)
	_ = json.Unmarshal(raw, &fields)
	value, _ := fields[field].(string)

	return value
}

// startFakeAlertList serves items under key at path, filtered by kind and team_id as the real
// list endpoints are, and two to a page so a short list still walks the cursor. It records
// each request's query.
func startFakeAlertList(t *testing.T, path, key string, items []any) (string, *[]url.Values) {
	t.Helper()

	queries := []url.Values{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "GET "+path, r.Method+" "+r.URL.Path)
		query := r.URL.Query()
		queries = append(queries, query)

		matching := lo.Filter(items, func(item any, _ int) bool {
			return (!query.Has("kind") || alertListField(item, "kind") == query.Get("kind")) &&
				(!query.Has("team_id") || alertListField(item, "team_id") == query.Get("team_id"))
		})
		if query.Has("after") {
			_, start, _ := lo.FindIndexOf(matching, func(item any) bool { return alertListField(item, "id") == query.Get("after") })
			matching = matching[start+1:]
		}
		pageSize, err := strconv.Atoi(query.Get("page_size"))
		require.NoError(t, err)
		page := matching[:min(len(matching), pageSize, 2)]

		meta := map[string]any{"page_size": pageSize}
		if len(page) < len(matching) {
			meta["after"] = alertListField(page[len(page)-1], "id")
		}
		writeJSON(t, w, map[string]any{key: page, "pagination_meta": meta})
	}))
	t.Cleanup(server.Close)

	return server.URL, &queries
}
