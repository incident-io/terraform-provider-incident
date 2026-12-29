package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
	"github.com/incident-io/terraform-provider-incident/v7/internal/provider/models"
)

// The V3 escalation path templates API takes the same nodes as V2, with the same JSON
// fields, except for a target's high/low setting: V2's urgency is V3's interruption_level.
// This is the template's twin of pathSequenceCodecV3, and works the same way: it converts
// each node as V2 does, bridges it to its V3 type with models.ConvertAPIType, and sets the
// targets itself.

// templateSequenceCodecV3 is the codec for an escalation path template's nodes written and
// read through V3.
type templateSequenceCodecV3 struct{}

func (templateSequenceCodecV3) LeafPayload(ctx context.Context, id string, node escalationPathNode, diags *diag.Diagnostics) (client.EscalationPathTemplateNodePayloadV3, bool) {
	v2, ok := templateSequenceCodec{}.LeafPayload(ctx, id, node, diags)
	if !ok {
		return client.EscalationPathTemplateNodePayloadV3{Id: id}, false
	}

	payload := models.ConvertAPIType[client.EscalationPathTemplateNodePayloadV3](v2)
	if node.Level != nil && payload.Level != nil {
		payload.Level.Targets = escalationPathTemplateTargetsToPayloadV3(ctx, node.Level.Targets, diags)
	}
	if node.NotifyChannel != nil && payload.NotifyChannel != nil {
		payload.NotifyChannel.Targets = escalationPathTemplateTargetsToPayloadV3(ctx, node.NotifyChannel.Targets, diags)
	}
	return payload, true
}

func (templateSequenceCodecV3) BranchPayload(id string, conditions []client.ConditionPayloadV2, thenPath, elsePath []client.EscalationPathTemplateNodePayloadV3) client.EscalationPathTemplateNodePayloadV3 {
	return client.EscalationPathTemplateNodePayloadV3{
		Id:   id,
		Type: client.EscalationPathTemplateNodePayloadV3TypeIfElse,
		IfElse: &client.EscalationPathTemplateNodeIfElsePayloadV3{
			Conditions: lo.ToPtr(models.ConvertAPIType[[]client.ConditionPayloadV3](conditions)),
			ThenPath:   thenPath,
			ElsePath:   elsePath,
		},
	}
}

func (templateSequenceCodecV3) NodeID(node client.EscalationPathTemplateNodeV3) string {
	return node.Id
}
func (templateSequenceCodecV3) NodeType(node client.EscalationPathTemplateNodeV3) string {
	return string(node.Type)
}

func (templateSequenceCodecV3) Branch(node client.EscalationPathTemplateNodeV3) ([]client.ConditionV2, []client.EscalationPathTemplateNodeV3, []client.EscalationPathTemplateNodeV3, bool) {
	if node.IfElse == nil {
		return nil, nil, nil, false
	}
	return models.ConvertAPIType[[]client.ConditionV2](node.IfElse.Conditions), node.IfElse.ThenPath, node.IfElse.ElsePath, true
}

func (templateSequenceCodecV3) Leaf(ctx context.Context, node client.EscalationPathTemplateNodeV3, diags *diag.Diagnostics) (escalationPathNode, bool) {
	converted, ok := templateSequenceCodec{}.Leaf(ctx, models.ConvertAPIType[client.EscalationPathTemplateNodeV2](node), diags)
	if !ok {
		return converted, false
	}

	if node.Level != nil && converted.Level != nil {
		converted.Level.Targets = escalationPathTemplateTargetsFromAPIV3(ctx, node.Level.Targets, diags)
	}
	if node.NotifyChannel != nil && converted.NotifyChannel != nil {
		converted.NotifyChannel.Targets = escalationPathTemplateTargetsFromAPIV3(ctx, node.NotifyChannel.Targets, diags)
	}
	return converted, true
}

// showEscalationPathTemplate reads a template through the API version given, and builds
// state from it. Like showEscalationPath, a V2 read refused with a 409, because the
// template now has urgency conditions, reads through V3 instead.
func showEscalationPathTemplate(ctx context.Context, apiClient *client.ClientWithResponses, id string, version escalationPathAPIVersion, prior *escalationPathTemplateModel, diags *diag.Diagnostics) (*escalationPathTemplateModel, error) {
	if version == escalationPathAPIV2 {
		result, err := apiClient.EscalationPathTemplatesV2ShowWithResponse(ctx, id) //nolint:staticcheck // v2 escalation paths are deprecated; moving off them is separate work.
		switch {
		case isConflict(err):
			tflog.Info(ctx, fmt.Sprintf("Escalation path template %s branches on urgency, so V2 can't read it: reading it through V3.", id))
		case err != nil:
			return nil, err
		case result.JSON200 == nil:
			return nil, fmt.Errorf("unexpected response from API (status %s)", result.Status())
		default:
			return (&escalationPathTemplateResource{}).buildModel(ctx, result.JSON200.EscalationPathTemplate, prior, diags), nil
		}
	}

	result, err := apiClient.EscalationPathTemplatesV3ShowWithResponse(ctx, id)
	if err != nil {
		return nil, err
	}
	if result.JSON200 == nil {
		return nil, fmt.Errorf("unexpected response from API (status %s)", result.Status())
	}
	return (&escalationPathTemplateResource{}).buildModelV3(ctx, result.JSON200.EscalationPathTemplate, prior, diags), nil
}
