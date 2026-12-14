package models

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/samber/lo"
)

func TestAIEnabledKeepsState(t *testing.T) {
	settingsSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"enabled":    schema.BoolAttribute{Required: true},
		"ai_enabled": AIEnabledAttribute(""),
	}}
	objectType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
		"enabled": tftypes.Bool, "ai_enabled": tftypes.Bool,
	}}
	settings := func(enabled, aiEnabled any) tftypes.Value {
		return tftypes.NewValue(objectType, map[string]tftypes.Value{
			"enabled":    tftypes.NewValue(tftypes.Bool, enabled),
			"ai_enabled": tftypes.NewValue(tftypes.Bool, aiEnabled),
		})
	}

	cases := []struct {
		name    string
		enabled any
		state   *tftypes.Value
		config  types.Bool
		want    types.Bool
	}{
		{
			name:    "keeps AI grouping turned on in the dashboard",
			enabled: true,
			state:   lo.ToPtr(settings(true, true)),
			config:  types.BoolNull(),
			want:    types.BoolValue(true),
		},
		{
			name:    "plans false when grouping is turned off",
			enabled: false,
			state:   lo.ToPtr(settings(true, true)),
			config:  types.BoolNull(),
			want:    types.BoolValue(false),
		},
		{
			name:    "leaves the value to the API while grouping is unknown",
			enabled: tftypes.UnknownValue,
			state:   lo.ToPtr(settings(true, true)),
			config:  types.BoolNull(),
			want:    types.BoolUnknown(),
		},
		{
			name:    "leaves a new resource to the API",
			enabled: true,
			config:  types.BoolNull(),
			want:    types.BoolUnknown(),
		},
		{
			name:    "leaves a state from before the attribute to the API",
			enabled: true,
			state:   lo.ToPtr(settings(true, nil)),
			config:  types.BoolNull(),
			want:    types.BoolUnknown(),
		},
		{
			name:    "leaves an unknown config alone",
			enabled: true,
			state:   lo.ToPtr(settings(true, true)),
			config:  types.BoolUnknown(),
			want:    types.BoolUnknown(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := tfsdk.State{Schema: settingsSchema, Raw: tftypes.NewValue(objectType, nil)}
			stateValue := types.BoolNull()
			if tc.state != nil {
				state.Raw = *tc.state
				var aiEnabled types.Bool
				state.GetAttribute(context.Background(), path.Root("ai_enabled"), &aiEnabled)
				stateValue = aiEnabled
			}

			req := planmodifier.BoolRequest{
				Path:        path.Root("ai_enabled"),
				Plan:        tfsdk.Plan{Schema: settingsSchema, Raw: settings(tc.enabled, tftypes.UnknownValue)},
				PlanValue:   types.BoolUnknown(),
				ConfigValue: tc.config,
				State:       state,
				StateValue:  stateValue,
			}
			resp := &planmodifier.BoolResponse{PlanValue: req.PlanValue}
			aiEnabledKeepsState{}.PlanModifyBool(context.Background(), req, resp)

			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected diagnostics: %v", resp.Diagnostics)
			}
			if !resp.PlanValue.Equal(tc.want) {
				t.Fatalf("planned %s, want %s", resp.PlanValue, tc.want)
			}
		})
	}
}

func TestAIEnabledPointer(t *testing.T) {
	if AIEnabledPointer(types.BoolNull()) != nil {
		t.Fatal("a null value must be left out, so the API keeps its current value")
	}
	if AIEnabledPointer(types.BoolUnknown()) != nil {
		t.Fatal("an unknown value must be left out, so the API keeps its current value")
	}
	if got := AIEnabledPointer(types.BoolValue(false)); got == nil || *got {
		t.Fatalf("got %v, want false", got)
	}
}

func TestUseConfigAIEnabled(t *testing.T) {
	configSchema := schema.Schema{Attributes: map[string]schema.Attribute{
		"default": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
			"settings": schema.SingleNestedAttribute{Optional: true, Attributes: map[string]schema.Attribute{
				"ai_enabled": schema.BoolAttribute{Optional: true},
			}},
		}},
	}}
	settingsType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"ai_enabled": tftypes.Bool}}
	defaultType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"settings": settingsType}}
	rootType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{"default": defaultType}}
	config := func(aiEnabled any) tfsdk.Config {
		return tfsdk.Config{Schema: configSchema, Raw: tftypes.NewValue(rootType, map[string]tftypes.Value{
			"default": tftypes.NewValue(defaultType, map[string]tftypes.Value{
				"settings": tftypes.NewValue(settingsType, map[string]tftypes.Value{
					"ai_enabled": tftypes.NewValue(tftypes.Bool, aiEnabled),
				}),
			}),
		})}
	}

	cases := []struct {
		name      string
		aiEnabled any
		want      *bool
	}{
		{name: "sends nothing when the config leaves it out", aiEnabled: nil, want: nil},
		{name: "sends the configured value", aiEnabled: false, want: lo.ToPtr(false)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			branch := &TeamGroupingPreferenceBranchModel{Settings: &TeamGroupingPreferenceSettingsModel{
				Enabled:   types.BoolValue(true),
				AIEnabled: types.BoolValue(true),
			}}
			if diags := branch.UseConfigAIEnabled(context.Background(), config(tc.aiEnabled)); diags.HasError() {
				t.Fatalf("unexpected diagnostics: %v", diags)
			}

			got := branch.toPayload().Settings.AiEnabled
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("sent %v, want %v", got, tc.want)
			}
		})
	}

	t.Run("sends nothing when the config has no settings", func(t *testing.T) {
		branch := &TeamGroupingPreferenceBranchModel{Settings: &TeamGroupingPreferenceSettingsModel{
			Enabled:   types.BoolValue(true),
			AIEnabled: types.BoolValue(true),
		}}
		noSettings := tfsdk.Config{Schema: configSchema, Raw: tftypes.NewValue(rootType, map[string]tftypes.Value{
			"default": tftypes.NewValue(defaultType, nil),
		})}
		if diags := branch.UseConfigAIEnabled(context.Background(), noSettings); diags.HasError() {
			t.Fatalf("unexpected diagnostics: %v", diags)
		}
		if got := branch.toPayload().Settings.AiEnabled; got != nil {
			t.Fatalf("sent %v, want nothing", *got)
		}
	})
}
