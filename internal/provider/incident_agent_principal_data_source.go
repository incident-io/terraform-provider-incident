package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"

	"github.com/incident-io/terraform-provider-incident/v7/internal/apischema"
	"github.com/incident-io/terraform-provider-incident/v7/internal/provider/models"
)

var (
	_ datasource.DataSource              = &IncidentAgentPrincipalDataSource{}
	_ datasource.DataSourceWithConfigure = &IncidentAgentPrincipalDataSource{}
)

func NewIncidentAgentPrincipalDataSource() datasource.DataSource {
	return &IncidentAgentPrincipalDataSource{}
}

type IncidentAgentPrincipalDataSource struct {
	dataSourceConfigurer
}

func (d *IncidentAgentPrincipalDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_principal"
}

func (d *IncidentAgentPrincipalDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: fmt.Sprintf("%s\n\n%s", apischema.Def("AgentPrincipalV2").Value.Description,
			"Use this data source to look up an agent principal by `id`, including one made in the "+
				"dashboard. Give it permissions by setting an `incident_access_grant`'s `principal` to its "+
				"`principal`."),
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("AgentPrincipalV2", "id"),
				Required:            true,
			},
			"name": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("AgentPrincipalV2", "name"),
				Computed:            true,
			},
			"kind": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("AgentPrincipalV2", "kind"),
				Computed:            true,
			},
			"source": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("AgentPrincipalV2", "source"),
				Computed:            true,
			},
			"principal": schema.SingleNestedAttribute{
				Computed: true,
				MarkdownDescription: "The principal that names this agent principal in an `incident_access_grant`. " +
					"Set a grant's `principal` to it, as in `principal = data.incident_agent_principal.example.principal`.",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "Always `agent_principal`.",
					},
					"id": schema.StringAttribute{
						Computed:            true,
						MarkdownDescription: "The ID of this agent principal.",
					},
				},
			},
		},
	}
}

func (d *IncidentAgentPrincipalDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data models.AgentPrincipalDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := d.client.AgentPrincipalsV2ShowWithResponse(ctx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent principal, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent principal, unexpected response: %s", result.Status()))
		return
	}

	model := models.AgentPrincipalDataSourceModel{}.FromAPI(result.JSON200.AgentPrincipal)
	resp.Diagnostics.Append(resp.State.Set(ctx, &model)...)
}
