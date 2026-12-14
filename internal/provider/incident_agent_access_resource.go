package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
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
	_ resource.Resource                   = &IncidentAgentAccessResource{}
	_ resource.ResourceWithConfigure      = &IncidentAgentAccessResource{}
	_ resource.ResourceWithImportState    = &IncidentAgentAccessResource{}
	_ resource.ResourceWithValidateConfig = &IncidentAgentAccessResource{}
)

type IncidentAgentAccessResource struct {
	resourceConfigurer
}

func NewIncidentAgentAccessResource() resource.Resource {
	return &IncidentAgentAccessResource{}
}

func (r *IncidentAgentAccessResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_agent_access"
}

func (r *IncidentAgentAccessResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: apischema.TagDocstring("Agents V2") + `

This resource manages one agent's default access: the grants it always holds. Something with its
own access, such as an ` + "`incident_workflow`" + ` with ` + "`agent_access`" + `, holds this default as well,
so a change here reaches it too. Each organization has one agent of each kind, so there is nothing
to create: applying this resource replaces that agent's grants with the ones in the config.

The grants must include the agent's locked privileges on the organization. They aren't added for
you, and the API refuses a save that leaves one out.

Agents can't be deleted, so destroying this resource stops Terraform managing the agent's access
and leaves the access as it is.`,
		Attributes: map[string]schema.Attribute{
			"kind": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: apischema.EnumValuesDescription("AgentV2", "kind") + " Changing it manages a different agent.",
				Validators: []validator.String{
					stringvalidator.OneOf(apischema.EnumValues("AgentV2", "kind")...),
				},
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"grants": schema.SetNestedAttribute{
				Required: true,
				MarkdownDescription: apischema.Docstring("AgentsUpdateAccessPayloadV2", "grants") +
					". These replace every grant the agent holds, so a resource left out loses its grant.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"resource": schema.SingleNestedAttribute{
							Required:            true,
							MarkdownDescription: apischema.Docstring("AgentGrantV2", "resource"),
							Attributes: map[string]schema.Attribute{
								"type": schema.StringAttribute{
									Required:            true,
									MarkdownDescription: apischema.EnumValuesDescription("AgentGrantResourceV2", "type"),
									Validators: []validator.String{
										stringvalidator.OneOf(apischema.EnumValues("AgentGrantResourceV2", "type")...),
									},
								},
								"id": schema.StringAttribute{
									Optional:            true,
									MarkdownDescription: apischema.Docstring("AgentGrantResourceV2", "id"),
								},
							},
						},
						"privileges": schema.SetAttribute{
							Required:            true,
							ElementType:         types.StringType,
							MarkdownDescription: apischema.Docstring("AgentGrantV2", "privileges"),
							// The API drops a grant with no privileges, which would read back
							// as a missing grant.
							Validators: []validator.Set{
								setvalidator.SizeAtLeast(1),
							},
						},
					},
				},
			},
		},
	}
}

func (r *IncidentAgentAccessResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var grants types.Set
	if req.Config.GetAttribute(ctx, path.Root("grants"), &grants).HasError() {
		return
	}
	models.ValidateAgentAccessGrants(ctx, grants, path.Root("grants"), &resp.Diagnostics)
}

// Create takes over the agent's access: every agent already exists, so this sets its grants.
func (r *IncidentAgentAccessResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan models.AgentAccessResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, ok := r.updateAccess(ctx, plan, &resp.Diagnostics)
	if !ok {
		return
	}
	tflog.Trace(ctx, fmt.Sprintf("set the default access of the %s agent", state.Kind.ValueString()))

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAgentAccessResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state models.AgentAccessResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.AgentsV2ShowWithResponse(ctx, client.AgentsV2ShowParamsKind(state.Kind.ValueString()))
	if isNotFound(err) {
		tflog.Warn(ctx, fmt.Sprintf("Agent of kind %s not found: removing from state.", state.Kind.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent access, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to read agent access: unexpected response from API (status %s)", result.Status()))
		return
	}

	newState := models.AgentAccessFromAPI(result.JSON200.Agent)
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

func (r *IncidentAgentAccessResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan models.AgentAccessResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	state, ok := r.updateAccess(ctx, plan, &resp.Diagnostics)
	if !ok {
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Delete stops Terraform managing the agent's access. Agents can't be deleted, and taking
// their grants away would stop them working, so the access stays as it is.
func (r *IncidentAgentAccessResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state models.AgentAccessResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	tflog.Info(ctx, fmt.Sprintf("Stopped managing the default access of the %s agent, and left it in place.", state.Kind.ValueString()))
}

// ImportState takes the agent's kind, such as investigations.
func (r *IncidentAgentAccessResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	result, err := r.client.AgentsV2ShowWithResponse(ctx, client.AgentsV2ShowParamsKind(req.ID))
	if isNotFound(err) {
		resp.Diagnostics.AddError("Agent Not Found",
			fmt.Sprintf("No agent of kind %q exists. Import by one of: %v.", req.ID, apischema.EnumValues("AgentV2", "kind")))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read agent access, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error",
			fmt.Sprintf("Unable to read agent access: unexpected response from API (status %s)", result.Status()))
		return
	}

	state := models.AgentAccessFromAPI(result.JSON200.Agent)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// updateAccess sets the agent's grants to the plan's, and returns the state the API reads back.
func (r *IncidentAgentAccessResource) updateAccess(
	ctx context.Context, plan models.AgentAccessResourceModel, diags *diag.Diagnostics,
) (models.AgentAccessResourceModel, bool) {
	payload, payloadDiags := plan.ToPayload(ctx)
	diags.Append(payloadDiags...)
	if diags.HasError() {
		return models.AgentAccessResourceModel{}, false
	}

	kind := plan.Kind.ValueString()
	result, err := r.client.AgentsV2UpdateAccessWithResponse(ctx, client.AgentsV2UpdateAccessParamsKind(kind), payload)
	if err != nil {
		diags.AddError("Client Error", fmt.Sprintf("Unable to set the default access of the %s agent, got error: %s", kind, err))
		return models.AgentAccessResourceModel{}, false
	}
	if result.JSON200 == nil {
		diags.AddError("Client Error",
			fmt.Sprintf("Unable to set the default access of the %s agent: unexpected response from API (status %s)", kind, result.Status()))
		return models.AgentAccessResourceModel{}, false
	}

	return models.AgentAccessFromAPI(result.JSON200.Agent), true
}
