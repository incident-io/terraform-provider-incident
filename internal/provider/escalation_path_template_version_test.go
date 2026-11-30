package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
	"github.com/incident-io/terraform-provider-incident/v7/internal/provider/models"
)

// These are the version tests in incident_escalation_path_version_test.go, for templates.

// templateLevelNode is a template level whose one target binds to the template's
// primary_schedule param, setting urgency and interruption_level as given.
func templateLevelNode(t *testing.T, urgency, interruptionLevel types.String) escalationPathNode {
	t.Helper()

	targets, d := types.ListValueFrom(context.Background(), types.ObjectType{AttrTypes: escalationPathTemplateTargetAttrTypes()}, []escalationPathTemplateTarget{{
		ID:                types.StringNull(),
		Type:              types.StringValue("schedule"),
		Urgency:           urgency,
		InterruptionLevel: interruptionLevel,
		ScheduleMode:      types.StringValue("currently_on_call"),
		SelectedRotaID:    types.StringNull(),
		Binding: lo.ToPtr(models.IncidentEngineParamBinding{
			ArrayValue:     types.ListNull(models.ParamBindingValueType()),
			Value:          types.ObjectNull(models.ParamBindingValueAttrTypes()),
			ValueReference: types.StringValue("primary_schedule"),
			Values:         types.ListNull(models.ParamBindingValuesListType().ElemType),
		}),
	}})
	if d.HasError() {
		t.Fatalf("building targets: %+v", d)
	}

	return escalationPathNode{
		ID: types.StringNull(),
		Level: &IncidentEscalationPathNodeLevel{
			Targets:          targets,
			TimeToAckSeconds: types.Int64Value(300),
			AckMode:          types.StringValue("first"),
		},
	}
}

func templateModel(t *testing.T, sequences map[string][]escalationPathNode) *escalationPathTemplateModel {
	t.Helper()

	var diags diag.Diagnostics
	value := sequencesToMap(context.Background(), escalationPathTemplateNodeAttrTypes(), sequences, &diags)
	if diags.HasError() {
		t.Fatalf("building sequences map: %+v", diags)
	}
	return &escalationPathTemplateModel{Start: types.StringValue("main"), Sequences: value}
}

func TestEscalationPathTemplateVersionOf(t *testing.T) {
	ctx := context.Background()
	v2Target := templateLevelNode(t, types.StringValue("high"), types.StringNull())
	v3Target := templateLevelNode(t, types.StringNull(), types.StringValue("high"))

	for _, tc := range []struct {
		name      string
		sequences map[string][]escalationPathNode
		want      escalationPathAPIVersion
	}{
		{"targets setting urgency", map[string][]escalationPathNode{"main": {v2Target}}, escalationPathAPIV2},
		{"targets setting interruption_level", map[string][]escalationPathNode{"main": {v3Target}}, escalationPathAPIV3},
		{
			"a branch on priority",
			map[string][]escalationPathNode{"main": {v3Target, branchWith(priorityIf(t, "01P1"))}, "urgent": {v3Target}},
			escalationPathAPIV2,
		},
		{
			"a branch on urgency",
			map[string][]escalationPathNode{"main": {v3Target, branchWith(urgencyIf(t, "01HIGH"))}, "urgent": {v3Target}},
			escalationPathAPIV3,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			if got := escalationPathTemplateVersionOf(ctx, templateModel(t, tc.sequences), &diags); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
			if diags.HasError() {
				t.Fatalf("unexpected errors: %+v", diags)
			}
		})
	}
}

func TestValidateEscalationPathTemplateVersion(t *testing.T) {
	ctx := context.Background()

	var diags diag.Diagnostics
	escalationPathTemplateVersionedOf(templateModel(t, map[string][]escalationPathNode{
		"main": {
			templateLevelNode(t, types.StringValue("high"), types.StringNull()),
			templateLevelNode(t, types.StringNull(), types.StringValue("high")),
		},
	})).validateVersion(ctx, &diags)

	if diags.ErrorsCount() != 1 {
		t.Fatalf("got %d errors, want 1: %+v", diags.ErrorsCount(), diags)
	}
	got := diags.Errors()[0]
	if got.Summary() != "Escalation path template mixes deprecated and current attributes" {
		t.Errorf("got summary %q", got.Summary())
	}
	for _, want := range []string{
		"This escalation path template uses the deprecated urgency",
		"so an escalation path template must use one set throughout",
		`sequences["main"].nodes[0].level.targets[0].urgency`,
		`sequences["main"].nodes[1].level.targets[0].interruption_level`,
	} {
		if !strings.Contains(got.Detail(), want) {
			t.Errorf("detail doesn't say %q:\n%s", want, got.Detail())
		}
	}
}

func TestValidateEscalationPathTemplateInterruptionLevels(t *testing.T) {
	ctx := context.Background()
	neither := templateLevelNode(t, types.StringNull(), types.StringNull())

	for _, tc := range []struct {
		name  string
		other escalationPathNode
		want  string
	}{
		{"a template using interruption_level", templateLevelNode(t, types.StringNull(), types.StringValue("high")), "Set interruption_level"},
		// Suggesting interruption_level here would lead to the mixed-attributes error.
		{"a template still using urgency", templateLevelNode(t, types.StringValue("high"), types.StringNull()), "as the rest of this escalation path template does"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			escalationPathTemplateVersionedOf(templateModel(t, map[string][]escalationPathNode{
				"main": {tc.other, neither},
			})).validateInterruptionLevels(ctx, &diags)

			if diags.ErrorsCount() != 1 {
				t.Fatalf("got %d errors, want 1: %+v", diags.ErrorsCount(), diags)
			}
			if got := diags.Errors()[0].Detail(); !strings.Contains(got, tc.want) {
				t.Errorf("got %q, want it to say %q", got, tc.want)
			}
		})
	}
}

func TestTemplateSequenceCodecV3(t *testing.T) {
	ctx := context.Background()

	sequences := map[string][]escalationPathNode{
		"main":   {templateLevelNode(t, types.StringNull(), types.StringValue("high")), branchWith(urgencyIf(t, "01HIGH"))},
		"urgent": {templateLevelNode(t, types.StringNull(), types.StringValue("high"))},
	}

	var diags diag.Diagnostics
	payload := unflattenSequencesWith(ctx, templateSequenceCodecV3{}, "main", sequences, &diags)
	if diags.HasError() {
		t.Fatalf("unexpected errors: %+v", diags)
	}

	t.Run("sends interruption_level, the binding and urgency conditions", func(t *testing.T) {
		target := payload[0].Level.Targets[0]
		if target.InterruptionLevel != client.EscalationPathTargetWithBindingPayloadV3InterruptionLevelHigh {
			t.Errorf("got interruption_level %q, want high", target.InterruptionLevel)
		}
		if target.Binding == nil || target.Binding.Value == nil || lo.FromPtr(target.Binding.Value.Reference) != "primary_schedule" {
			t.Errorf("got binding %+v, want it bound to primary_schedule", target.Binding)
		}
		conditions := *payload[1].IfElse.Conditions
		if len(conditions) != 1 || conditions[0].Subject != "escalation.urgency" {
			t.Errorf("got conditions %+v, want one on escalation.urgency", conditions)
		}
	})

	t.Run("reads back what it sent", func(t *testing.T) {
		start, got := flattenSequencesWith(ctx, templateSequenceCodecV3{}, apiTemplateNodesV3(payload), escalationPathPriorNames{start: "main", sequences: sequences}, &diags)
		reconcileTemplateBindingSpelling(ctx, got, sequences, &diags)
		if diags.HasError() {
			t.Fatalf("unexpected errors: %+v", diags)
		}
		if start != "main" {
			t.Errorf("got start %q, want main", start)
		}

		targets := decodeTemplateTargets(ctx, got["urgent"][0].Level.Targets, &diags)
		if targets[0].InterruptionLevel.ValueString() != "high" || !targets[0].Urgency.IsNull() {
			t.Errorf("got target %+v, want interruption_level high and no urgency", targets[0])
		}
		if targets[0].Binding == nil || targets[0].Binding.ValueReference.ValueString() != "primary_schedule" {
			t.Errorf("got binding %+v, want value_reference primary_schedule", targets[0].Binding)
		}

		branch := got["main"][1].Branch
		if branch == nil || !branch.If.UrgencyOneOf.Equal(urgencyIf(t, "01HIGH").UrgencyOneOf) || !branch.If.PriorityOneOf.IsNull() {
			t.Errorf("got branch %+v, want it on urgency 01HIGH", branch)
		}
	})
}

// apiTemplateNodesV3 is apiNodesV3 for template nodes: what the API would hand back for a
// payload.
func apiTemplateNodesV3(payload []client.EscalationPathTemplateNodePayloadV3) []client.EscalationPathTemplateNodeV3 {
	return lo.Map(payload, func(node client.EscalationPathTemplateNodePayloadV3, _ int) client.EscalationPathTemplateNodeV3 {
		var ifElse *client.EscalationPathTemplateNodeIfElsePayloadV3
		ifElse, node.IfElse = node.IfElse, nil

		// Leaves have the same JSON shape in the payload and the response.
		out := models.ConvertAPIType[client.EscalationPathTemplateNodeV3](node)
		if ifElse != nil {
			conditions := apiConditions(models.ConvertAPIType[[]client.ConditionPayloadV2](lo.FromPtr(ifElse.Conditions)))
			out.IfElse = &client.EscalationPathTemplateNodeIfElseV3{
				Conditions: models.ConvertAPIType[[]client.ConditionV3](conditions),
				ThenPath:   apiTemplateNodesV3(ifElse.ThenPath),
				ElsePath:   apiTemplateNodesV3(ifElse.ElsePath),
			}
		}
		return out
	})
}
