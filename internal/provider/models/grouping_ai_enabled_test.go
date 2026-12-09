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
