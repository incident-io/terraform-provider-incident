package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/incident-io/terraform-provider-incident/v7/internal/apischema"
	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
	"github.com/incident-io/terraform-provider-incident/v7/internal/provider/models"
)

var (
	_ resource.Resource                = &IncidentAgentPrincipalResource{}
	_ resource.ResourceWithConfigure   = &IncidentAgentPrincipalResource{}
	_ resource.ResourceWithImportState = &IncidentAgentPrincipalResource{}
)

type IncidentAgentPrincipalResource struct {
	resourceConfigurer
}

func NewIncidentAgentPrincipalResource() resource.Resource {
	return &IncidentAgentPrincipalResource{}
}

func (r *IncidentAgentPrincipalResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_principal"
}

func (r *IncidentAgentPrincipalResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An agent principal holds access of its own for a kind of agent, on top of that " +
			"agent's default access. Give it privileges with `incident_access_grant`, setting the grant's " +
			"`principal` to this resource's `principal`.\n\n" +
			"This resource manages agent principals made through the API. To give access to one made in " +
			"the dashboard, such as an agent's default, look it up with the `incident_agent_principal` " +
			"data source instead.\n\n" +
			"Deleting an agent principal also deletes its grants, and detaches it from any workflow it " +
			"is attached to.",
		Attributes: map[string]schema.Attribute{
			"unlock_in_dashboard": unlockInDashboardAttribute(),
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: apischema.Docstring("AgentPrincipalV2", "id"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: apischema.Docstring("AgentPrincipalsCreatePayloadV2", "name"),
			},
			"kind": schema.StringAttribute{
				Required: true,
				MarkdownDescription: apischema.DescribeEnumValues(
					"The kind of agent whose default access it adds to. Changing it replaces the agent principal.",
					"AgentPrincipalsCreatePayloadV2", "kind"),
				Validators: []validator.String{
					stringvalidator.OneOf(apischema.EnumValues("AgentPrincipalsCreatePayloadV2", "kind")...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"principal": schema.SingleNestedAttribute{
				Computed: true,
				MarkdownDescription: "The principal that names this agent principal in an `incident_access_grant`. " +
					"Set a grant's `principal` to it, as in `principal = incident_agent_principal.example.principal`.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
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

func (r *IncidentAgentPrincipalResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data models.AgentPrincipalResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.AgentPrincipalsV2CreateWithResponse(ctx, data.ToCreatePayload())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create agent principal '%s', got error: %s", data.Name.ValueString(), err))
		return
	}
	if result.JSON201 == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create agent principal: unexpected response from API (status %s)", result.Status()))
		return
	}
	principal := result.JSON201.AgentPrincipal

	if shouldClaim(data.UnlockInDashboard) {
		claimResource(ctx, r.client, principal.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAgentPrincipal, r.terraformVersion)
	}

	tflog.Trace(ctx, fmt.Sprintf("created an agent principal with id=%s", principal.Id))

	state := models.AgentPrincipalResourceModel{}.FromAPI(principal, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAgentPrincipalResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data models.AgentPrincipalResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	principal, notFound, err := r.show(ctx, data.ID.ValueString())
	if notFound {
		tflog.Warn(ctx, fmt.Sprintf("Agent principal with ID %s not found: removing from state.", data.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent principal, got error: %s", err))
		return
	}

	state := models.AgentPrincipalResourceModel{}.FromAPI(*principal, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAgentPrincipalResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data models.AgentPrincipalResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.AgentPrincipalsV2UpdateWithResponse(ctx, data.ID.ValueString(), data.ToUpdatePayload())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update agent principal, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update agent principal: unexpected response from API (status %s)", result.Status()))
		return
	}
	principal := result.JSON200.AgentPrincipal

	if shouldClaim(data.UnlockInDashboard) {
		claimResource(ctx, r.client, principal.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAgentPrincipal, r.terraformVersion)
	} else {
		unclaimResource(ctx, r.client, principal.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAgentPrincipal)
	}

	state := models.AgentPrincipalResourceModel{}.FromAPI(principal, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAgentPrincipalResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data models.AgentPrincipalResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.AgentPrincipalsV2DestroyWithResponse(ctx, data.ID.ValueString())
	if err != nil {
		httpErr := client.HTTPError{}
		if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete agent principal, got error: %s", err))
		return
	}
}

// ImportState imports an agent principal made through the API. One made in the dashboard
// can't be renamed, deleted or claimed through the API, so it is refused here and pointed at
// the data source.
func (r *IncidentAgentPrincipalResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	principal, notFound, err := r.show(ctx, req.ID)
	if notFound {
		resp.Diagnostics.AddError("Agent Principal Not Found", fmt.Sprintf("No agent principal with ID %q exists.", req.ID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent principal, got error: %s", err))
		return
	}
	if principal.Source != client.AgentPrincipalV2SourceApi {
		resp.Diagnostics.AddError("Cannot Import Agent Principal",
			fmt.Sprintf("Agent principal %q was made in the dashboard, so Terraform can't manage it. "+
				"Look it up with the incident_agent_principal data source to give it access.", req.ID))
		return
	}

	claimResourceOnImport(ctx, r.client, principal.Id, &resp.Diagnostics,
		client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAgentPrincipal, r.terraformVersion,
		r.markImportedAsManaged)

	state := models.AgentPrincipalResourceModel{}.FromAPI(*principal, types.BoolNull())
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// show fetches an agent principal, and reports separately whether it no longer exists.
func (r *IncidentAgentPrincipalResource) show(ctx context.Context, id string) (*client.AgentPrincipalV2, bool, error) {
	result, err := r.client.AgentPrincipalsV2ShowWithResponse(ctx, id)
	if err != nil {
		httpErr := client.HTTPError{}
		if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
			return nil, true, nil
		}
		return nil, false, err
	}
	if result.JSON200 == nil {
		return nil, false, fmt.Errorf("unexpected response from API (status %s)", result.Status())
	}

	return &result.JSON200.AgentPrincipal, false, nil
}
