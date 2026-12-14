package models

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// AIEnabledAttribute is ai_enabled on a single grouping default, such as a route's or a
// preference's. Left out of the config, it keeps the value the API holds, so turning AI
// grouping on in the dashboard survives the next apply.
func AIEnabledAttribute(description string) schema.BoolAttribute {
	return schema.BoolAttribute{
		Optional:            true,
		Computed:            true,
		MarkdownDescription: description,
		PlanModifiers:       []planmodifier.Bool{aiEnabledKeepsState{}},
	}
}

// AIEnabledPointer is the ai_enabled to send: nil when the config leaves it out, so the
// API keeps its current value.
func AIEnabledPointer(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}

	return value.ValueBoolPointer()
}

// UseConfigAIEnabled sets the route's ai_enabled to the config's value before the payload
// is built from the plan. See useConfigAIEnabled.
func (m *AlertRouteResourceModel) UseConfigAIEnabled(ctx context.Context, config tfsdk.Config) diag.Diagnostics {
	if m.GroupingConfig == nil || m.GroupingConfig.Default == nil {
		return nil
	}

	return useConfigAIEnabled(ctx, config, path.Root("grouping_config").AtName("default").AtName("ai_enabled"), &m.GroupingConfig.Default.AIEnabled)
}

// UseConfigAIEnabled sets a preference's default ai_enabled to the config's value before the
// payload is built from the plan. See useConfigAIEnabled.
func (b *TeamGroupingPreferenceBranchModel) UseConfigAIEnabled(ctx context.Context, config tfsdk.Config) diag.Diagnostics {
	if b == nil || b.Settings == nil {
		return nil
	}

	return useConfigAIEnabled(ctx, config, path.Root("default").AtName("settings").AtName("ai_enabled"), &b.Settings.AIEnabled)
}

// useConfigAIEnabled replaces the planned value with the config's. When the config leaves
// ai_enabled out, the plan holds the stored value, and sending that back could undo a change
// made in the dashboard since the last refresh. Left out, nothing is sent and the API keeps
// what it has.
func useConfigAIEnabled(ctx context.Context, config tfsdk.Config, p path.Path, planned *types.Bool) diag.Diagnostics {
	var value types.Bool
	diags := config.GetAttribute(ctx, p, &value)
	if !diags.HasError() {
		*planned = value
	}

	return diags
}

// aiEnabledKeepsState plans an unset ai_enabled as the value in state. The API turns AI
// grouping off when grouping is off, so with the sibling enabled planned false it plans
// false instead, and with enabled unknown it leaves the value to the API.
type aiEnabledKeepsState struct{}

func (m aiEnabledKeepsState) Description(ctx context.Context) string {
	return "Keeps the current value when unset, and plans false when grouping is off."
}

func (m aiEnabledKeepsState) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m aiEnabledKeepsState) PlanModifyBool(ctx context.Context, req planmodifier.BoolRequest, resp *planmodifier.BoolResponse) {
	if !req.PlanValue.IsUnknown() || req.ConfigValue.IsUnknown() {
		return
	}

	var enabled types.Bool
	resp.Diagnostics.Append(req.Plan.GetAttribute(ctx, req.Path.ParentPath().AtName("enabled"), &enabled)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if enabled.IsUnknown() {
		return
	}
	if !enabled.IsNull() && !enabled.ValueBool() {
		resp.PlanValue = types.BoolValue(false)
		return
	}

	// A state from before the attribute existed holds null, which must plan unknown so the
	// API's value doesn't fail the consistency check.
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() {
		return
	}
	resp.PlanValue = req.StateValue
}
