package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/list"

	"github.com/incident-io/terraform-provider-incident/v6/internal/client"
	"github.com/incident-io/terraform-provider-incident/v6/internal/provider/models"
)

var (
	_ list.ListResource              = &IncidentAlertRulesResource{}
	_ list.ListResourceWithConfigure = &IncidentAlertRulesResource{}
)

func NewIncidentAlertRulesListResource() list.ListResource {
	return &IncidentAlertRulesResource{}
}

func (r *IncidentAlertRulesResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = alertListSchema("AlertRuleSetV3")
	resp.Schema.MarkdownDescription = "Lists the organisation's sets of alert rules, each as it would be imported. On Terraform 1.14 or " +
		"later, `terraform query -generate-config-out=alert_rules.tf` writes a resource and an import block for each."
}

func (r *IncidentAlertRulesResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var filter alertListFilter
	if diags := req.Config.Get(ctx, &filter); diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	fetch := func(pageSize int64, after *string) ([]client.AlertRuleSetV3, *string, error) {
		result, err := r.client.AlertRulesV3ListWithResponse(ctx, &client.AlertRulesV3ListParams{
			PageSize: &pageSize,
			After:    after,
			Kind:     (*client.AlertRulesV3ListParamsKind)(filter.Kind.ValueStringPointer()),
			TeamId:   filter.TeamID.ValueStringPointer(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("unable to list alert rules, got error: %w", err)
		}
		if result.JSON200 == nil {
			return nil, nil, fmt.Errorf("unable to list alert rules: unexpected response from API (status %s)", result.Status())
		}

		return result.JSON200.AlertRuleSets, result.JSON200.PaginationMeta.After, nil
	}
	stream.Results = listAlertResults(ctx, req, fetch, func(set client.AlertRuleSetV3) (string, string, any) {
		displayName := fmt.Sprintf("%s rules", set.Kind)
		if set.TeamId != nil {
			displayName = fmt.Sprintf("team rules for %s", *set.TeamId)
		}
		state := models.AlertRuleSetResourceModel{}.FromAPI(set, nil)

		return set.Id, displayName, &state
	})
}
