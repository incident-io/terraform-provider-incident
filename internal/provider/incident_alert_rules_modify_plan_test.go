package provider

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/incident-io/terraform-provider-incident/v6/internal/client"
	"github.com/incident-io/terraform-provider-incident/v6/internal/provider/models"
)

// startFakeAlertRulesList serves the list endpoint ModifyPlan reads to find existing rules,
// filtered by kind and team as the real one is. It counts the requests, so
// a case can show the plan only asks when it needs to.
func startFakeAlertRulesList(t *testing.T, existing ...client.AlertRuleSetV3) (*client.ClientWithResponses, *int) {
	t.Helper()

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		assert.Equal(t, "GET /v3/alert_rules", r.Method+" "+r.URL.Path)

		kind, teamID := r.URL.Query().Get("kind"), r.URL.Query().Get("team_id")
		sets := lo.Filter(existing, func(set client.AlertRuleSetV3, _ int) bool {
			return string(set.Kind) == kind && (teamID == "" || lo.FromPtr(set.TeamId) == teamID)
		})

		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(client.AlertRulesListResultV3{AlertRuleSets: sets}))
	}))
	t.Cleanup(server.Close)

	api, err := client.New(t.Context(), "test-key", server.URL, "test")
	require.NoError(t, err)

	return api, &requests
}

// alertRulesPlanValue is a set of rules of the given kind, or null for none. Team rules belong
// to the team 01TEAM.
func alertRulesPlanValue(t *testing.T, s schema.Schema, id, kind string) tftypes.Value {
	t.Helper()

	plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
	if kind != "" {
		model := models.AlertRuleSetResourceModel{
			ID:                types.StringValue(id),
			UnlockInDashboard: types.BoolNull(),
			Kind:              types.StringValue(kind),
			TeamID:            types.StringNull(),
			Version:           types.Int64Null(),
		}
		if kind == string(client.AlertRuleSetV3KindTeam) {
			model.TeamID = types.StringValue("01TEAM")
		}
		if id == "" {
			model.ID = types.StringUnknown()
		}
		require.False(t, plan.Set(t.Context(), &model).HasError())
	}

	return plan.Raw
}

// modifyAlertRulesPlan plans kind over a prior set of priorKind, where an empty priorKind is a create.
func modifyAlertRulesPlan(t *testing.T, api *client.ClientWithResponses, priorKind, kind string) resource.ModifyPlanResponse {
	t.Helper()

	r := &IncidentAlertRulesResource{resourceConfigurer: withClient(api)}
	s := declaredResourceSchema(t.Context(), r)
	id := lo.Ternary(priorKind == "", "", "01EXISTING")

	var resp resource.ModifyPlanResponse
	r.ModifyPlan(t.Context(), resource.ModifyPlanRequest{
		Plan:  tfsdk.Plan{Schema: s, Raw: alertRulesPlanValue(t, s, id, kind)},
		State: tfsdk.State{Schema: s, Raw: alertRulesPlanValue(t, s, id, priorKind)},
	}, &resp)

	return resp
}

func TestAlertRulesModifyPlan(t *testing.T) {
	required := client.AlertRuleSetV3{Id: "01REQUIRED", Kind: client.AlertRuleSetV3KindRequired}

	t.Run("creating required rules that exist says to import them", func(t *testing.T) {
		api, _ := startFakeAlertRulesList(t, required)

		resp := modifyAlertRulesPlan(t, api, "", "required")

		require.True(t, resp.Diagnostics.HasError())
		withPath, ok := resp.Diagnostics.Errors()[0].(diag.DiagnosticWithPath)
		require.True(t, ok)
		assert.Equal(t, path.Root("kind"), withPath.Path())
		assert.Equal(t, "Alert rules already exist", resp.Diagnostics.Errors()[0].Summary())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), `id = "01REQUIRED"`)
	})

	t.Run("creating required rules fails when the lookup fails", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		}))
		t.Cleanup(server.Close)
		api, err := client.New(t.Context(), "test-key", server.URL, "test")
		require.NoError(t, err)

		resp := modifyAlertRulesPlan(t, api, "", "required")

		require.True(t, resp.Diagnostics.HasError())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "Unable to check for existing alert rules")
	})

	t.Run("creating default rules when only required rules exist", func(t *testing.T) {
		api, _ := startFakeAlertRulesList(t, required)

		resp := modifyAlertRulesPlan(t, api, "", "default")

		assert.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
	})

	t.Run("creating rules for a team that has them says to import them", func(t *testing.T) {
		team := client.AlertRuleSetV3{Id: "01TEAMRULES", Kind: client.AlertRuleSetV3KindTeam, TeamId: lo.ToPtr("01TEAM")}
		api, _ := startFakeAlertRulesList(t, required, team)

		resp := modifyAlertRulesPlan(t, api, "", "team")

		require.True(t, resp.Diagnostics.HasError())
		assert.Equal(t, "Alert rules already exist", resp.Diagnostics.Errors()[0].Summary())
		assert.Contains(t, resp.Diagnostics.Errors()[0].Detail(), "This team already has rules, with ID 01TEAMRULES")
	})

	t.Run("creating rules for a team without them", func(t *testing.T) {
		other := client.AlertRuleSetV3{Id: "01OTHERRULES", Kind: client.AlertRuleSetV3KindTeam, TeamId: lo.ToPtr("01OTHER")}
		api, requests := startFakeAlertRulesList(t, required, other)

		resp := modifyAlertRulesPlan(t, api, "", "team")

		assert.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.Equal(t, 1, *requests)
	})

	t.Run("changing kind fails", func(t *testing.T) {
		api, requests := startFakeAlertRulesList(t, required)

		resp := modifyAlertRulesPlan(t, api, "team", "default")

		require.True(t, resp.Diagnostics.HasError())
		assert.Equal(t, "Kind cannot change", resp.Diagnostics.Errors()[0].Summary())
		assert.Zero(t, *requests)
	})

	t.Run("updating required rules keeps their kind", func(t *testing.T) {
		api, requests := startFakeAlertRulesList(t, required)

		resp := modifyAlertRulesPlan(t, api, "required", "required")

		assert.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)
		assert.Zero(t, *requests)
	})
}

// planBlocksEnabled plans config over a prior state, where a nil prior is a create, and returns
// each planned block's enabled. A block is an id and its enabled, null where the config omits it.
func planBlocksEnabled(t *testing.T, prior, config []models.AlertRuleBlockModel) []types.Bool {
	t.Helper()

	r := &IncidentAlertRulesResource{}
	s := declaredResourceSchema(t.Context(), r)
	value := func(blocks []models.AlertRuleBlockModel) tftypes.Value {
		plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
		if blocks != nil {
			require.False(t, plan.Set(t.Context(), &models.AlertRuleSetResourceModel{
				ID:                types.StringValue("01EXISTING"),
				UnlockInDashboard: types.BoolNull(),
				Kind:              types.StringValue("default"),
				TeamID:            types.StringNull(),
				Version:           types.Int64Null(),
				Blocks:            blocks,
			}).HasError())
		}
		return plan.Raw
	}
	// Terraform plans a computed attribute the config omits as unknown.
	planned := lo.Map(config, func(block models.AlertRuleBlockModel, _ int) models.AlertRuleBlockModel {
		if block.Enabled.IsNull() {
			block.Enabled = types.BoolUnknown()
		}
		return block
	})

	resp := resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: value(planned)}}
	r.ModifyPlan(t.Context(), resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: s, Raw: value(config)},
		Plan:   tfsdk.Plan{Schema: s, Raw: value(planned)},
		State:  tfsdk.State{Schema: s, Raw: value(prior)},
	}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	var got models.AlertRuleSetResourceModel
	require.False(t, resp.Plan.Get(t.Context(), &got).HasError())

	return lo.Map(got.Blocks, func(block models.AlertRuleBlockModel, _ int) types.Bool { return block.Enabled })
}

func TestAlertRulesModifyPlanBlockEnabled(t *testing.T) {
	block := func(id string, enabled types.Bool) models.AlertRuleBlockModel {
		return models.AlertRuleBlockModel{ID: types.StringValue(id), Enabled: enabled}
	}
	on, off, omitted := types.BoolValue(true), types.BoolValue(false), types.BoolNull()

	t.Run("a create plans omitted blocks as enabled", func(t *testing.T) {
		got := planBlocksEnabled(t, nil, []models.AlertRuleBlockModel{block("a", omitted), block("b", off)})
		assert.Equal(t, []types.Bool{on, off}, got)
	})

	t.Run("a reorder keeps each block's state by id", func(t *testing.T) {
		got := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", off), block("b", on)},
			[]models.AlertRuleBlockModel{block("b", omitted), block("a", omitted)})
		assert.Equal(t, []types.Bool{on, off}, got)
	})

	t.Run("an inserted block starts enabled", func(t *testing.T) {
		got := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", off), block("b", off)},
			[]models.AlertRuleBlockModel{block("a", omitted), block("new", omitted), block("b", omitted)})
		assert.Equal(t, []types.Bool{off, on, off}, got)
	})

	t.Run("toggling plans the configured value", func(t *testing.T) {
		disabled := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", on)}, []models.AlertRuleBlockModel{block("a", off)})
		assert.Equal(t, []types.Bool{off}, disabled)

		enabled := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", off)}, []models.AlertRuleBlockModel{block("a", on)})
		assert.Equal(t, []types.Bool{on}, enabled)
	})

	t.Run("removing enabled from the config keeps the state's value", func(t *testing.T) {
		got := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", off)}, []models.AlertRuleBlockModel{block("a", omitted)})
		assert.Equal(t, []types.Bool{off}, got)
	})

	t.Run("state written before blocks had enabled is left for the API", func(t *testing.T) {
		got := planBlocksEnabled(t,
			[]models.AlertRuleBlockModel{block("a", omitted)}, []models.AlertRuleBlockModel{block("a", omitted)})
		assert.Equal(t, []types.Bool{types.BoolUnknown()}, got)
	})
}

// planEscalatesPrivate plans config's actions, in one branch, over the prior state's, and
// returns each planned is_private.
func planEscalatesPrivate(t *testing.T, prior, config []models.AlertRuleActionV3Model) []types.Bool {
	t.Helper()

	r := &IncidentAlertRulesResource{}
	s := declaredResourceSchema(t.Context(), r)
	value := func(actions []models.AlertRuleActionV3Model) tftypes.Value {
		plan := tfsdk.Plan{Schema: s, Raw: tftypes.NewValue(s.Type().TerraformType(t.Context()), nil)}
		require.False(t, plan.Set(t.Context(), &models.AlertRuleSetResourceModel{
			ID:                types.StringValue("01EXISTING"),
			UnlockInDashboard: types.BoolNull(),
			Kind:              types.StringValue("default"),
			TeamID:            types.StringNull(),
			Version:           types.Int64Null(),
			Blocks: []models.AlertRuleBlockModel{{
				ID:       types.StringValue("block"),
				Enabled:  types.BoolValue(true),
				Branches: []models.AlertRuleBranchModel{{ID: types.StringValue("branch"), Actions: actions}},
			}},
		}).HasError())
		return plan.Raw
	}
	// Terraform plans a computed attribute the config omits as unknown when anything changes.
	planned := lo.Map(config, func(action models.AlertRuleActionV3Model, _ int) models.AlertRuleActionV3Model {
		if action.Escalate != nil && action.Escalate.IsPrivate.IsNull() {
			escalate := *action.Escalate
			escalate.IsPrivate = types.BoolUnknown()
			action.Escalate = &escalate
		}
		return action
	})

	resp := resource.ModifyPlanResponse{Plan: tfsdk.Plan{Schema: s, Raw: value(planned)}}
	r.ModifyPlan(t.Context(), resource.ModifyPlanRequest{
		Config: tfsdk.Config{Schema: s, Raw: value(config)},
		Plan:   tfsdk.Plan{Schema: s, Raw: value(planned)},
		State:  tfsdk.State{Schema: s, Raw: value(prior)},
	}, &resp)
	require.False(t, resp.Diagnostics.HasError(), "%v", resp.Diagnostics)

	var got models.AlertRuleSetResourceModel
	require.False(t, resp.Plan.Get(t.Context(), &got).HasError())

	return lo.Map(got.Blocks[0].Branches[0].Actions, func(action models.AlertRuleActionV3Model, _ int) types.Bool {
		if action.Escalate == nil {
			return types.BoolNull()
		}
		return action.Escalate.IsPrivate
	})
}

func TestAlertRulesModifyPlanEscalateIsPrivate(t *testing.T) {
	escalate := func(id string, isPrivate types.Bool) models.AlertRuleActionV3Model {
		return models.AlertRuleActionV3Model{
			ID:       lo.Ternary(id == "", types.StringNull(), types.StringValue(id)),
			Type:     types.StringValue("escalate"),
			Escalate: &models.AlertRuleEscalateActionV3Model{AutoCancel: types.BoolValue(false), IsPrivate: isPrivate},
		}
	}
	post := models.AlertRuleActionV3Model{ID: types.StringNull(), Type: types.StringValue("post_slack"), PostSlack: &models.AlertRulePostActionV3Model{}}
	private, public, omitted, unknown := types.BoolValue(true), types.BoolValue(false), types.BoolNull(), types.BoolUnknown()

	t.Run("a reorder keeps each action's value by id", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("a", private), escalate("b", public)},
			[]models.AlertRuleActionV3Model{escalate("b", omitted), escalate("a", omitted)})
		assert.Equal(t, []types.Bool{public, private}, got)
	})

	t.Run("a new action is left for the API", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("a", private)},
			[]models.AlertRuleActionV3Model{escalate("a", omitted), escalate("b", omitted)})
		assert.Equal(t, []types.Bool{private, unknown}, got)
	})

	t.Run("an action without an id keeps the value at its place", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("", private)},
			[]models.AlertRuleActionV3Model{escalate("", omitted)})
		assert.Equal(t, []types.Bool{private}, got)
	})

	t.Run("an imported action, whose config has no id, keeps the value at its place", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("01SERVER", private)},
			[]models.AlertRuleActionV3Model{escalate("", omitted)})
		assert.Equal(t, []types.Bool{private}, got)
	})

	t.Run("an action inserted before one without an id doesn't hand its value on", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("", private)},
			[]models.AlertRuleActionV3Model{post, escalate("", omitted)})
		assert.Equal(t, []types.Bool{omitted, unknown}, got)
	})

	t.Run("the config's value wins", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("a", private)},
			[]models.AlertRuleActionV3Model{escalate("a", public)})
		assert.Equal(t, []types.Bool{public}, got)
	})

	t.Run("a stored null is left for the API", func(t *testing.T) {
		got := planEscalatesPrivate(t,
			[]models.AlertRuleActionV3Model{escalate("a", omitted)},
			[]models.AlertRuleActionV3Model{escalate("a", omitted)})
		assert.Equal(t, []types.Bool{unknown}, got)
	})
}
