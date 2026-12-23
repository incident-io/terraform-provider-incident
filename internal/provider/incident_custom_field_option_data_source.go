package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/apischema"
	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

var (
	_ datasource.DataSource              = &IncidentCustomFieldOptionDataSource{}
	_ datasource.DataSourceWithConfigure = &IncidentCustomFieldOptionDataSource{}
)

func NewIncidentCustomFieldOptionDataSource() datasource.DataSource {
	return &IncidentCustomFieldOptionDataSource{}
}

type IncidentCustomFieldOptionDataSource struct {
	dataSourceConfigurer
}

func (i *IncidentCustomFieldOptionDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "This data source provides information about a custom field option.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("CustomFieldOptionV1", "id"),
				Computed:            true,
			},
			"custom_field_id": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("CustomFieldOptionV1", "custom_field_id"),
				Required:            true,
			},
			"value": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("CustomFieldOptionV1", "value"),
				Required:            true,
			},
			"sort_key": schema.Int64Attribute{
				MarkdownDescription: apischema.Docstring("CustomFieldOptionV1", "sort_key"),
				Optional:            true,
			},
		},
	}
}

func (i *IncidentCustomFieldOptionDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_custom_field_option"
}

func (i *IncidentCustomFieldOptionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data IncidentCustomFieldOptionResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.CustomFieldID.IsNull() {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to find custom field options, got error: %s", "custom_field_id must be set"))
		return
	}
	if data.Value.IsNull() {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to find custom field options, got error: %s", "value must be set"))
		return
	}

	customFieldOption, err := i.findByValue(ctx, data.CustomFieldID.ValueString(), data.Value.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read custom field options, got error: %s", err))
		return
	}

	if customFieldOption == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to find custom field option, got error: %s", "Custom field option not found"))
		return
	}

	modelResp := new(IncidentCustomFieldOptionResource).buildModel(*customFieldOption)

	resp.Diagnostics.Append(resp.State.Set(ctx, &modelResp)...)
}

// customFieldOptionListPageSize is the largest page the list endpoint accepts.
const customFieldOptionListPageSize = 250

// findByValue pages the custom field's options until one matches value exactly, and
// returns nil if none does. The list endpoint has no value filter.
func (i *IncidentCustomFieldOptionDataSource) findByValue(ctx context.Context, customFieldID, value string) (*client.CustomFieldOptionV1, error) {
	var after *string

	for {
		result, err := i.client.CustomFieldOptionsV1ListWithResponse(ctx, &client.CustomFieldOptionsV1ListParams{
			CustomFieldId: customFieldID,
			PageSize:      lo.ToPtr(int64(customFieldOptionListPageSize)),
			After:         after,
		})
		if err != nil {
			return nil, err
		}
		if result.JSON200 == nil {
			return nil, fmt.Errorf("unexpected response listing custom field options: %s", result.Status())
		}

		option, found := lo.Find(result.JSON200.CustomFieldOptions, func(option client.CustomFieldOptionV1) bool {
			return option.Value == value
		})
		if found {
			return &option, nil
		}

		// The endpoint returns an after cursor only while another page may exist, so an
		// absent one ends the walk.
		after = result.JSON200.PaginationMeta.After
		if after == nil {
			return nil, nil
		}
	}
}
