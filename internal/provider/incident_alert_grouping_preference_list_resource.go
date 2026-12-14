package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/list"

	"github.com/incident-io/terraform-provider-incident/v6/internal/client"
	"github.com/incident-io/terraform-provider-incident/v6/internal/provider/models"
)

var (
	_ list.ListResource              = &IncidentAlertGroupingPreferenceResource{}
	_ list.ListResourceWithConfigure = &IncidentAlertGroupingPreferenceResource{}
)

func NewIncidentAlertGroupingPreferenceListResource() list.ListResource {
	return &IncidentAlertGroupingPreferenceResource{}
}

func (r *IncidentAlertGroupingPreferenceResource) ListResourceConfigSchema(_ context.Context, _ list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = alertListSchema("AlertGroupingPreferenceV3")
	resp.Schema.MarkdownDescription = "Lists the organisation's default grouping preference and each team's, as each would be imported. " +
		"On Terraform 1.14 or later, `terraform query -generate-config-out=grouping.tf` writes a resource and an import block for each."
}

func (r *IncidentAlertGroupingPreferenceResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	var filter alertListFilter
	if diags := req.Config.Get(ctx, &filter); diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	fetch := func(pageSize int64, after *string) ([]client.AlertGroupingPreferenceV3, *string, error) {
		result, err := r.client.AlertGroupingPreferencesV3ListWithResponse(ctx, &client.AlertGroupingPreferencesV3ListParams{
			PageSize: &pageSize,
			After:    after,
			Kind:     (*client.AlertGroupingPreferencesV3ListParamsKind)(filter.Kind.ValueStringPointer()),
			TeamId:   filter.TeamID.ValueStringPointer(),
		})
		if err != nil {
			return nil, nil, fmt.Errorf("unable to list grouping preferences, got error: %w", err)
		}
		if result.JSON200 == nil {
			return nil, nil, fmt.Errorf("unable to list grouping preferences: unexpected response from API (status %s)", result.Status())
		}

		return result.JSON200.AlertGroupingPreferences, result.JSON200.PaginationMeta.After, nil
	}
	stream.Results = listAlertResults(ctx, req, fetch, func(preference client.AlertGroupingPreferenceV3) (string, string, any) {
		displayName := "default grouping preference"
		if preference.TeamId != nil {
			displayName = fmt.Sprintf("grouping preference for team %s", *preference.TeamId)
		}
		state := models.AlertGroupingPreferenceResourceModel{}.FromAPI(preference, nil)

		return preference.Id, displayName, &state
	})
}
