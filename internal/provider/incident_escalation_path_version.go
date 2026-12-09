package provider

import (
	"context"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"
)

// An escalation path or template is managed through the V2 or the V3 API, and its config
// says which.
// The two differ in two places:
//
//   - a target's high/low setting is urgency in V2 and interruption_level in V3;
//   - a branch tests the alert priority (priority_one_of) in V2, and the escalation urgency
//     (urgency_one_of) in V3. Neither API accepts the other's.
//
// One setting any V2 field goes through V2, so existing configs keep working unchanged.
// Anything else goes through V3, which can also read everything V2 can. One setting fields
// from both is an error, since neither API could take it.

type escalationPathAPIVersion int

const (
	escalationPathAPIV2 escalationPathAPIVersion = iota + 2
	escalationPathAPIV3
)

func (v escalationPathAPIVersion) String() string {
	return fmt.Sprintf("V%d", int(v))
}

// escalationPathVersionedFields lists the version-specific fields a path sets, as the
// paths a user would recognise in their config.
type escalationPathVersionedFields struct {
	v2 []string
	v3 []string
}

// version is the API this path goes through: V2 when it sets any V2 field, and V3
// otherwise.
func (f escalationPathVersionedFields) version() escalationPathAPIVersion {
	if len(f.v2) > 0 {
		return escalationPathAPIV2
	}
	return escalationPathAPIV3
}

// escalationPathVersioned is what picking an API version needs to know about a resource:
// its sequences, what to call it in a message, and how to read its targets' high/low
// setting. Escalation paths and templates differ only in their target type.
type escalationPathVersioned struct {
	noun           string
	sequences      types.Map
	targetSettings func(context.Context, types.List, *diag.Diagnostics) []escalationPathTargetSetting
}

// escalationPathTargetSetting is a target's high/low setting under its two names.
type escalationPathTargetSetting struct {
	Urgency           types.String
	InterruptionLevel types.String
}

func escalationPathVersionedOf(data *escalationPathModel) escalationPathVersioned {
	return escalationPathVersioned{
		noun:      "escalation path",
		sequences: data.Sequences,
		targetSettings: func(ctx context.Context, list types.List, diags *diag.Diagnostics) []escalationPathTargetSetting {
			return lo.Map(decodeTargets(ctx, list, diags), func(target IncidentEscalationPathTarget, _ int) escalationPathTargetSetting {
				return escalationPathTargetSetting{Urgency: target.Urgency, InterruptionLevel: target.InterruptionLevel}
			})
		},
	}
}

func escalationPathTemplateVersionedOf(data *escalationPathTemplateModel) escalationPathVersioned {
	return escalationPathVersioned{
		noun:      "escalation path template",
		sequences: data.Sequences,
		targetSettings: func(ctx context.Context, list types.List, diags *diag.Diagnostics) []escalationPathTargetSetting {
			return lo.Map(decodeTemplateTargets(ctx, list, diags), func(target escalationPathTemplateTarget, _ int) escalationPathTargetSetting {
				return escalationPathTargetSetting{Urgency: target.Urgency, InterruptionLevel: target.InterruptionLevel}
			})
		},
	}
}

// fields walks the sequences for the fields that pick the version. countUnknown says
// whether a value that isn't known yet counts as set. Picking a version counts it, since
// such a value almost always resolves to one. Reporting a mix doesn't, since two unknowns
// can be alternatives that resolve to one version, like the two sides of a conditional.
//
// A templated path has no sequences, so it sets nothing and goes through V3.
func (v escalationPathVersioned) fields(ctx context.Context, countUnknown bool, diags *diag.Diagnostics) escalationPathVersionedFields {
	var fields escalationPathVersionedFields

	set := func(value attr.Value) bool {
		return !value.IsNull() && (countUnknown || !value.IsUnknown())
	}

	sequences := decodeSequences(ctx, v.sequences, diags)
	for _, key := range sortedKeys(sequences) {
		for index, node := range sequences[key] {
			nodePath := fmt.Sprintf("sequences[%q].nodes[%d]", key, index)

			for _, holder := range escalationPathNodeTargets(node) {
				for targetIndex, target := range v.targetSettings(ctx, holder.targets, diags) {
					targetPath := fmt.Sprintf("%s.%s.targets[%d]", nodePath, holder.block, targetIndex)
					if set(target.Urgency) {
						fields.v2 = append(fields.v2, targetPath+".urgency")
					}
					if set(target.InterruptionLevel) {
						fields.v3 = append(fields.v3, targetPath+".interruption_level")
					}
				}
			}

			if node.Branch != nil && node.Branch.If != nil {
				ifPath := nodePath + ".branch.if"
				if set(node.Branch.If.PriorityOneOf) {
					fields.v2 = append(fields.v2, ifPath+".priority_one_of")
				}
				if set(node.Branch.If.UrgencyOneOf) {
					fields.v3 = append(fields.v3, ifPath+".urgency_one_of")
				}
			}
		}
	}

	return fields
}

// version is the API version a plan or state goes through.
func (v escalationPathVersioned) version(ctx context.Context, diags *diag.Diagnostics) escalationPathAPIVersion {
	return v.fields(ctx, true, diags).version()
}

// oneOf is the attribute to suggest for a branch that tests nothing: the deprecated
// priority_one_of where the rest of the resource still uses the deprecated attributes, and
// urgency_one_of otherwise.
func (v escalationPathVersioned) oneOf(ctx context.Context, diags *diag.Diagnostics) string {
	if v.version(ctx, diags) == escalationPathAPIV2 {
		return "priority_one_of"
	}
	return "urgency_one_of"
}

// escalationPathTargetHolder is a node block holding targets, and the targets it holds.
type escalationPathTargetHolder struct {
	block   string
	targets types.List
}

// escalationPathNodeTargets returns the blocks of a node that hold targets, in schema
// order. A valid node has at most one.
func escalationPathNodeTargets(node escalationPathNode) []escalationPathTargetHolder {
	var holders []escalationPathTargetHolder
	if node.Level != nil {
		holders = append(holders, escalationPathTargetHolder{"level", node.Level.Targets})
	}
	if node.NotifyChannel != nil {
		holders = append(holders, escalationPathTargetHolder{"notify_channel", node.NotifyChannel.Targets})
	}
	return holders
}

// escalationPathVersionOf is the API version a path's plan or state goes through.
func escalationPathVersionOf(ctx context.Context, data *escalationPathModel, diags *diag.Diagnostics) escalationPathAPIVersion {
	return escalationPathVersionedOf(data).version(ctx, diags)
}

// escalationPathTemplateVersionOf is the API version a template's plan or state goes
// through.
func escalationPathTemplateVersionOf(ctx context.Context, data *escalationPathTemplateModel, diags *diag.Diagnostics) escalationPathAPIVersion {
	return escalationPathTemplateVersionedOf(data).version(ctx, diags)
}

// validateVersion rejects a resource mixing V2 and V3 fields, listing every one of them so
// the author can see what to change in one pass rather than one error at a time.
func (v escalationPathVersioned) validateVersion(ctx context.Context, diags *diag.Diagnostics) {
	fields := v.fields(ctx, false, diags)
	if len(fields.v2) == 0 || len(fields.v3) == 0 {
		return
	}

	diags.AddError(
		fmt.Sprintf("%s mixes deprecated and current attributes", capitalise(v.noun)),
		escalationPathMixedFieldsDetail(v.noun, fields),
	)
}

func escalationPathMixedFieldsDetail(noun string, fields escalationPathVersionedFields) string {
	var b strings.Builder
	fmt.Fprintf(&b, "This %s uses the deprecated urgency and priority_one_of attributes ", noun)
	b.WriteString("together with their replacements, interruption_level and urgency_one_of. ")
	b.WriteString("The two sets of attributes correspond to versions 2 and 3 of the incident.io public API, ")
	fmt.Fprintf(&b, "so an %s must use one set throughout. ", noun)
	b.WriteString("Replace the deprecated attributes with interruption_level and urgency_one_of.\n\n")

	b.WriteString("Deprecated (urgency, priority_one_of):\n")
	for _, field := range fields.v2 {
		fmt.Fprintf(&b, "  - %s\n", field)
	}

	b.WriteString("\nCurrent (interruption_level, urgency_one_of):\n")
	for _, field := range fields.v3 {
		fmt.Fprintf(&b, "  - %s\n", field)
	}

	return strings.TrimSuffix(b.String(), "\n")
}

// validateInterruptionLevels requires every target to say how loudly to page. A target
// setting both names is reported by validateVersion.
//
// A resource that still uses the deprecated attributes is told to set urgency, since
// following advice to set interruption_level there would only lead to the mixed-attributes
// error.
func (v escalationPathVersioned) validateInterruptionLevels(ctx context.Context, diags *diag.Diagnostics) {
	name, detail := "interruption_level", `Set interruption_level on this target, to "high" or "low".`
	if v.version(ctx, diags) == escalationPathAPIV2 {
		name, detail = "urgency", fmt.Sprintf(`Set urgency on this target, to "high" or "low", as the rest of this %s does. `+
			"urgency is deprecated: to replace it with interruption_level, change every target and branch in the %s at the same time.", v.noun, v.noun)
	}

	sequences := decodeSequences(ctx, v.sequences, diags)
	for _, key := range sortedKeys(sequences) {
		for index, node := range sequences[key] {
			for _, holder := range escalationPathNodeTargets(node) {
				for targetIndex, target := range v.targetSettings(ctx, holder.targets, diags) {
					if !target.Urgency.IsNull() || !target.InterruptionLevel.IsNull() {
						continue
					}
					diags.AddAttributeError(
						path.Root("sequences").AtMapKey(key).AtName("nodes").AtListIndex(index).
							AtName(holder.block).AtName("targets").AtListIndex(targetIndex).AtName(name),
						"Missing interruption level",
						detail,
					)
				}
			}
		}
	}
}

// capitalise upper-cases the first letter of an ASCII string.
func capitalise(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
