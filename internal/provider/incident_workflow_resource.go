package provider

import (
	"context"
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/apischema"
	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
	"github.com/incident-io/terraform-provider-incident/v7/internal/provider/models"
)

var (
	_ resource.Resource                   = &IncidentWorkflowResource{}
	_ resource.ResourceWithImportState    = &IncidentWorkflowResource{}
	_ resource.ResourceWithValidateConfig = &IncidentWorkflowResource{}
)

// privateIncidentScopes are the valid values for the private_incident_scope attribute.
var privateIncidentScopes = []string{"all", "owning_teams", "none"}

type IncidentWorkflowResource struct {
	resourceConfigurer
}

func NewIncidentWorkflowResource() resource.Resource {
	return &IncidentWorkflowResource{}
}

type IncidentWorkflowResourceModel struct {
	ID                        types.String                               `tfsdk:"id"`
	UnlockInDashboard         types.Bool                                 `tfsdk:"unlock_in_dashboard"`
	Name                      types.String                               `tfsdk:"name"`
	Folder                    types.String                               `tfsdk:"folder"`
	Shortform                 types.String                               `tfsdk:"shortform"`
	Trigger                   types.String                               `tfsdk:"trigger"`
	ConditionGroups           models.IncidentEngineConditionGroups       `tfsdk:"condition_groups"`
	Steps                     []IncidentWorkflowStep                     `tfsdk:"steps"`
	Expressions               models.IncidentEngineExpressions           `tfsdk:"expressions"`
	OnceFor                   []types.String                             `tfsdk:"once_for"`
	IncludePrivateIncidents   types.Bool                                 `tfsdk:"include_private_incidents"`
	PrivateIncidentScope      types.String                               `tfsdk:"private_incident_scope"`
	IncludePrivateEscalations types.Bool                                 `tfsdk:"include_private_escalations"`
	OwningTeamIDs             types.Set                                  `tfsdk:"owning_team_ids"`
	ContinueOnStepError       types.Bool                                 `tfsdk:"continue_on_step_error"`
	Delay                     *IncidentWorkflowDelay                     `tfsdk:"delay"`
	RunsOnIncidents           types.String                               `tfsdk:"runs_on_incidents"`
	RunsOnIncidentModes       types.Set                                  `tfsdk:"runs_on_incident_modes"`
	State                     types.String                               `tfsdk:"state"`
	AutoRunMode               types.String                               `tfsdk:"auto_run_mode"`
	FormFields                []IncidentWorkflowFormField                `tfsdk:"form_fields"`
	FailureNotificationConfig *IncidentWorkflowFailureNotificationConfig `tfsdk:"failure_notification_config"`
	AgentAccess               types.Object                               `tfsdk:"agent_access"`
}

// IncidentWorkflowFormField represents a form field presented to the user when
// they run a manual workflow, or confirm one that asks first. The value they
// provide is made available in the workflow scope under the field's key.
type IncidentWorkflowFormField struct {
	ID          types.String `tfsdk:"id"`
	Key         types.String `tfsdk:"key"`
	Title       types.String `tfsdk:"title"`
	Type        types.String `tfsdk:"type"`
	Description types.String `tfsdk:"description"`
	Array       types.Bool   `tfsdk:"array"`
	Required    types.Bool   `tfsdk:"required"`
}

type IncidentWorkflowStep struct {
	ForEach       types.String                       `tfsdk:"for_each"`
	ID            types.String                       `tfsdk:"id"`
	Name          types.String                       `tfsdk:"name"`
	ParamBindings models.IncidentEngineParamBindings `tfsdk:"param_bindings"`
}

type IncidentWorkflowDelay struct {
	ConditionsApplyOverDelay types.Bool  `tfsdk:"conditions_apply_over_delay"`
	ForSeconds               types.Int64 `tfsdk:"for_seconds"`
}

func (r *IncidentWorkflowResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_workflow"
}

func (r *IncidentWorkflowResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `This resource is used to manage Workflows.

We'd generally recommend building workflows in our [web dashboard](https://app.incident.io/~/workflows), and using the 'Export' flow to generate your Terraform, as it's easier to see what you've configured. You can also make changes to an existing workflow and copy the resulting Terraform without persisting it.`,
		Attributes: map[string]schema.Attribute{
			"unlock_in_dashboard": unlockInDashboardAttribute(),
			"id": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "id"),
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "name"),
				Required:            true,
			},
			"folder": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "folder"),
				Optional:            true,
			},
			"shortform": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "shortform"),
				Optional:            true,
			},
			"trigger": schema.StringAttribute{
				MarkdownDescription: apischema.Docstring("TriggerSlimV2", "name"),
				Required:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"condition_groups": models.ConditionGroupsAttribute(),
			"steps": schema.ListNestedAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "steps"),
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"for_each": schema.StringAttribute{
							Optional: true,
						},
						"id": schema.StringAttribute{
							Required: true,
						},
						"name": schema.StringAttribute{
							Required: true,
						},
						"param_bindings": models.ParamBindingsAttribute(),
					},
				},
			},
			"expressions": models.ExpressionsAttribute(),
			"once_for": schema.ListAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "once_for"),
				Required:            true,
				ElementType:         types.StringType,
			},
			"include_private_incidents": schema.BoolAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "include_private_incidents"),
				Optional:            true,
				Computed:            true,
				DeprecationMessage:  "Use `private_incident_scope` instead. When both are set they must agree (include_private_incidents is true for the all and owning_teams scopes, false for none).",
			},
			"private_incident_scope": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("WorkflowV2", "private_incident_scope"),
				Optional:            true,
				Computed:            true,
			},
			"include_private_escalations": schema.BoolAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "include_private_escalations"),
				Optional:            true,
				Computed:            true,
			},
			"owning_team_ids": schema.SetAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "owning_team_ids"),
				Optional:            true,
				ElementType:         types.StringType,
			},
			"continue_on_step_error": schema.BoolAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "continue_on_step_error"),
				Required:            true,
			},
			"delay": schema.SingleNestedAttribute{
				MarkdownDescription: "Configuration controlling workflow delay behaviour",
				Optional:            true,
				Attributes: map[string]schema.Attribute{
					"conditions_apply_over_delay": schema.BoolAttribute{
						MarkdownDescription: apischema.Docstring("WorkflowDelayV2", "conditions_apply_over_delay"),
						Required:            true,
					},
					"for_seconds": schema.Int64Attribute{
						MarkdownDescription: apischema.Docstring("WorkflowDelayV2", "for_seconds"),
						Required:            true,
					},
				},
			},
			"runs_on_incidents": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("WorkflowV2", "runs_on_incidents"),
				Required:            true,
			},
			"runs_on_incident_modes": schema.SetAttribute{
				MarkdownDescription: EnumValuesDescription("WorkflowV2", "runs_on_incident_modes"),
				Required:            true,
				ElementType:         types.StringType,
			},
			"state": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("WorkflowV2", "state"),
				Required:            true,
			},
			"auto_run_mode": schema.StringAttribute{
				MarkdownDescription: EnumValuesDescription("WorkflowsCreateWorkflowPayloadV2", "auto_run_mode"),
				Optional:            true,
				Computed:            true,
				Validators: []validator.String{
					stringvalidator.OneOf(enumValues("WorkflowV2", "auto_run_mode")...),
				},
				PlanModifiers: []planmodifier.String{
					// Leaving it out of config keeps the workflow's current mode,
					// so the prior state is what the API will report.
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"failure_notification_config": failureNotificationConfigAttribute(),
			"agent_access":                agentAccessAttribute(),
			"form_fields": schema.ListNestedAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowV2", "form_fields") +
					"\n\nThe order of the list is the order the fields appear in the form. " +
					"Either `form_fields = []` or omitting the attribute clears any existing fields.",
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "id"),
							Computed:            true,
							PlanModifiers: []planmodifier.String{
								// Correlates by key, not list position: see
								// formFieldIDPlanModifier.
								formFieldIDPlanModifier{},
							},
						},
						"key": schema.StringAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "key"),
							Required:            true,
						},
						"title": schema.StringAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "title"),
							Required:            true,
						},
						"type": schema.StringAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "type"),
							Required:            true,
						},
						"description": schema.StringAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "description"),
							Optional:            true,
						},
						"array": schema.BoolAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "array"),
							Required:            true,
						},
						"required": schema.BoolAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowFormFieldV2", "required"),
							Required:            true,
						},
					},
				},
			},
		},
	}
}

func (r *IncidentWorkflowResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *IncidentWorkflowResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	onceFor := []string{}
	for _, v := range data.OnceFor {
		onceFor = append(onceFor, v.ValueString())
	}

	runsOnIncidentModes := []client.WorkflowsCreateWorkflowPayloadV2RunsOnIncidentModes{}
	for _, v := range data.RunsOnIncidentModes.Elements() {
		if str, ok := v.(types.String); ok {
			runsOnIncidentModes = append(runsOnIncidentModes, client.WorkflowsCreateWorkflowPayloadV2RunsOnIncidentModes(str.ValueString()))
		}
	}

	payload := client.WorkflowsCreateWorkflowPayloadV2{
		Trigger:             data.Trigger.ValueString(),
		Name:                data.Name.ValueString(),
		OnceFor:             onceFor,
		ConditionGroups:     data.ConditionGroups.ToPayload(),
		Steps:               toPayloadSteps(data.Steps),
		Expressions:         data.Expressions.ToPayload(),
		RunsOnIncidents:     client.WorkflowsCreateWorkflowPayloadV2RunsOnIncidents(data.RunsOnIncidents.ValueString()),
		RunsOnIncidentModes: runsOnIncidentModes,
		Folder:              data.Folder.ValueStringPointer(),
		Shortform:           data.Shortform.ValueStringPointer(),
		OwningTeamIds:       toOwningTeamIDs(data.OwningTeamIDs),
		ContinueOnStepError: data.ContinueOnStepError.ValueBool(),
		State:               lo.ToPtr(client.WorkflowsCreateWorkflowPayloadV2State(data.State.ValueString())),
		FormFields:          toPayloadFormFields(data.FormFields),
		Annotations:         workflowAnnotations(data.UnlockInDashboard, r.terraformVersion),

		FailureNotificationConfig: toPayloadFailureNotificationConfig(data.FailureNotificationConfig),
	}

	// Forward whichever privacy fields and auto_run_mode the user set in config
	// (ValidateConfig already ensures the privacy fields agree). Read from config,
	// not the plan: they're Computed, so the plan can carry a value from state the
	// user never set.
	var cfgScope types.String
	var cfgBool types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("private_incident_scope"), &cfgScope)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("include_private_incidents"), &cfgBool)...)
	if !cfgScope.IsNull() {
		payload.PrivateIncidentScope = lo.ToPtr(client.WorkflowsCreateWorkflowPayloadV2PrivateIncidentScope(cfgScope.ValueString()))
	}
	if !cfgBool.IsNull() {
		payload.IncludePrivateIncidents = lo.ToPtr(cfgBool.ValueBool())
	}
	var cfgAutoRunMode types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("auto_run_mode"), &cfgAutoRunMode)...)
	if !cfgAutoRunMode.IsNull() && !cfgAutoRunMode.IsUnknown() {
		payload.AutoRunMode = lo.ToPtr(client.WorkflowsCreateWorkflowPayloadV2AutoRunMode(cfgAutoRunMode.ValueString()))
	}

	if !data.IncludePrivateEscalations.IsNull() {
		payload.IncludePrivateEscalations = lo.ToPtr(data.IncludePrivateEscalations.ValueBool())
	}

	// Read from config: the plan carries the prior state when agent_access is left out,
	// and leaving it out must send nothing so the workflow keeps its current access.
	var cfgAgentAccess types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("agent_access"), &cfgAgentAccess)...)
	agentAccess, diags := models.WorkflowAgentAccessToPayload(ctx, cfgAgentAccess)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	payload.AgentAccess = agentAccess

	if data.Delay != nil {
		payload.Delay = &client.WorkflowDelayV2{
			ConditionsApplyOverDelay: data.Delay.ConditionsApplyOverDelay.ValueBool(),
			ForSeconds:               data.Delay.ForSeconds.ValueInt64(),
		}
	}

	result, err := r.client.WorkflowsV2CreateWorkflowWithResponse(ctx, payload)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create workflow, got error: %s", err))
		return
	}

	tflog.Trace(ctx, fmt.Sprintf("created a workflow resource with id=%s", result.JSON201.Workflow.Id))
	// Unlike update and read, create has no skip_step_upgrades, so the response may
	// carry param_bindings the plan never set.
	// The API marks any write that isn't Terraform as managed externally, so an
	// unclaimed workflow has to be handed back to the dashboard explicitly.
	if !shouldClaim(data.UnlockInDashboard) {
		unclaimResource(ctx, r.client, result.JSON201.Workflow.Id, &resp.Diagnostics, client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeWorkflow)
	}

	data = r.buildModel(result.JSON201.Workflow, data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *IncidentWorkflowResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var state *IncidentWorkflowResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	var data *IncidentWorkflowResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	onceFor := []string{}
	for _, v := range data.OnceFor {
		onceFor = append(onceFor, v.ValueString())
	}

	runsOnIncidentModes := []client.WorkflowsUpdateWorkflowPayloadV2RunsOnIncidentModes{}
	for _, v := range data.RunsOnIncidentModes.Elements() {
		if str, ok := v.(types.String); ok {
			runsOnIncidentModes = append(runsOnIncidentModes, client.WorkflowsUpdateWorkflowPayloadV2RunsOnIncidentModes(str.ValueString()))
		}
	}

	payload := client.WorkflowsV2UpdateWorkflowJSONRequestBody{
		Name:                data.Name.ValueString(),
		ConditionGroups:     data.ConditionGroups.ToPayload(),
		Steps:               toPayloadSteps(data.Steps),
		Expressions:         data.Expressions.ToPayload(),
		OnceFor:             onceFor,
		RunsOnIncidents:     client.WorkflowsUpdateWorkflowPayloadV2RunsOnIncidents(data.RunsOnIncidents.ValueString()),
		RunsOnIncidentModes: runsOnIncidentModes,
		Folder:              data.Folder.ValueStringPointer(),
		Shortform:           data.Shortform.ValueStringPointer(),
		OwningTeamIds:       toOwningTeamIDs(data.OwningTeamIDs),
		ContinueOnStepError: data.ContinueOnStepError.ValueBool(),
		State:               lo.ToPtr(client.WorkflowsUpdateWorkflowPayloadV2State(data.State.ValueString())),
		FormFields:          toPayloadFormFields(data.FormFields),
		Annotations:         workflowAnnotations(data.UnlockInDashboard, r.terraformVersion),
		SkipStepUpgrades:    lo.ToPtr(true),

		FailureNotificationConfig: toPayloadFailureNotificationConfig(data.FailureNotificationConfig),
	}

	// Forward whichever privacy fields and auto_run_mode the user set in config
	// (ValidateConfig already ensures the privacy fields agree). Read from config,
	// not the plan: they're Computed, so the plan can carry a value from state the
	// user never set.
	var cfgScope types.String
	var cfgBool types.Bool
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("private_incident_scope"), &cfgScope)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("include_private_incidents"), &cfgBool)...)
	if !cfgScope.IsNull() {
		payload.PrivateIncidentScope = lo.ToPtr(client.WorkflowsUpdateWorkflowPayloadV2PrivateIncidentScope(cfgScope.ValueString()))
	}
	if !cfgBool.IsNull() {
		payload.IncludePrivateIncidents = lo.ToPtr(cfgBool.ValueBool())
	}
	var cfgAutoRunMode types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("auto_run_mode"), &cfgAutoRunMode)...)
	if !cfgAutoRunMode.IsNull() && !cfgAutoRunMode.IsUnknown() {
		payload.AutoRunMode = lo.ToPtr(client.WorkflowsUpdateWorkflowPayloadV2AutoRunMode(cfgAutoRunMode.ValueString()))
	}

	if !data.IncludePrivateEscalations.IsNull() {
		payload.IncludePrivateEscalations = lo.ToPtr(data.IncludePrivateEscalations.ValueBool())
	}

	// Read from config: the plan carries the prior state when agent_access is left out,
	// and leaving it out must send nothing so the workflow keeps its current access.
	var cfgAgentAccess types.Object
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("agent_access"), &cfgAgentAccess)...)
	agentAccess, diags := models.WorkflowAgentAccessToPayload(ctx, cfgAgentAccess)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	payload.AgentAccess = agentAccess

	if data.Delay != nil {
		payload.Delay = &client.WorkflowDelayV2{
			ConditionsApplyOverDelay: data.Delay.ConditionsApplyOverDelay.ValueBool(),
			ForSeconds:               data.Delay.ForSeconds.ValueInt64(),
		}
	}

	result, err := r.client.WorkflowsV2UpdateWorkflowWithResponse(ctx, state.ID.ValueString(), payload)
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update workflow, got error: %s", err))
		return
	}

	if !shouldClaim(data.UnlockInDashboard) {
		unclaimResource(ctx, r.client, result.JSON200.Workflow.Id, &resp.Diagnostics, client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeWorkflow)
	}

	data = r.buildModel(result.JSON200.Workflow, data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *IncidentWorkflowResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *IncidentWorkflowResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.WorkflowsV2ShowWorkflowWithResponse(ctx, data.ID.ValueString(), &client.WorkflowsV2ShowWorkflowParams{
		SkipStepUpgrades: lo.ToPtr(true),
	})
	if err != nil {
		// Check if error message contains any indication of a 404 not found
		httpErr := client.HTTPError{}
		if errors.As(err, &httpErr) && httpErr.StatusCode == 404 {
			tflog.Warn(ctx, fmt.Sprintf("Workflow with ID %s not found: removing from state.", data.ID.ValueString()))
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read workflow, got error: %s", err))
		return
	}

	data = r.buildModel(result.JSON200.Workflow, data)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *IncidentWorkflowResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data *IncidentWorkflowResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.WorkflowsV2DestroyWorkflowWithResponse(ctx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete workflow, got error: %s", err))
		return
	}
}

func (r *IncidentWorkflowResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	claimResourceOnImport(ctx, r.client, req.ID, &resp.Diagnostics, client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeWorkflow, r.terraformVersion, r.markImportedAsManaged)
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func toOwningTeamIDs(set types.Set) *[]string {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}

	teamIDs := []string{}
	for _, elem := range set.Elements() {
		if str, ok := elem.(types.String); ok {
			teamIDs = append(teamIDs, str.ValueString())
		}
	}

	return &teamIDs
}

// ValidateConfig runs every check the config has to pass. Each one judges its own
// diagnostics rather than the shared response, so one bad attribute doesn't hide
// another and send someone round the loop twice for one plan's worth of mistakes.
func (r *IncidentWorkflowResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	r.validateFormFieldKeys(ctx, req, resp)
	r.validatePrivateIncidentScope(ctx, req, resp)
	r.validateAgentAccess(ctx, req, resp)
}

// validateAgentAccess checks each grant names its resource the way the API expects: the
// organization without an ID, since the API key gives it, and anything else with one.
func (r *IncidentWorkflowResource) validateAgentAccess(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var configured types.Object
	if diags := req.Config.GetAttribute(ctx, path.Root("agent_access"), &configured); diags.HasError() {
		return
	}
	if configured.IsNull() || configured.IsUnknown() {
		return
	}
	var agentAccess models.WorkflowAgentAccess
	// Unknown grants can't be checked until apply, when Terraform validates again.
	if diags := configured.As(ctx, &agentAccess, basetypes.ObjectAsOptions{}); diags.HasError() {
		return
	}

	for _, grant := range agentAccess.Grants {
		resourceType, resourceID := grant.Resource.Type, grant.Resource.ID
		if resourceType.IsUnknown() || resourceID.IsUnknown() {
			continue
		}
		isOrganization := resourceType.ValueString() == models.AgentGrantResourceOrganization
		switch {
		case isOrganization && !resourceID.IsNull():
			resp.Diagnostics.AddAttributeError(path.Root("agent_access"),
				"Organization grant names an ID",
				"Leave out id for a grant on the organization: the API takes the organization from your API key.")
		case !isOrganization && (resourceID.IsNull() || resourceID.ValueString() == ""):
			resp.Diagnostics.AddAttributeError(path.Root("agent_access"),
				"Grant has no resource ID",
				fmt.Sprintf("A grant on a %s needs the id of the resource it applies to.", resourceType.ValueString()))
		}
	}
}

// agentAccessAttribute is Optional and Computed, so a config that leaves it out doesn't
// manage the workflow's agent access, and existing configs plan no change.
func agentAccessAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: apischema.Docstring("WorkflowV2", "agent_access") +
			"\n\nLeave it out to leave the workflow's agent access as it is, and not manage it in Terraform. " +
			"The agent steps hold these grants as well as the Workflows agent's access, so list only " +
			"what they need on top of it. " +
			"Set `grants = []` to move the workflow back to only the Workflows agent's access. " +
			"To manage it, the API key needs `access_grants.view` as well as `access_grants.update`: " +
			"the API leaves `agent_access` out for a key without `access_grants.view`.",
		Optional: true,
		Computed: true,
		PlanModifiers: []planmodifier.Object{
			objectplanmodifier.UseStateForUnknown(),
		},
		Attributes: map[string]schema.Attribute{
			"grants": schema.SetNestedAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowAgentAccessV2", "grants"),
				Required:            true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"resource": schema.SingleNestedAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowAgentGrantV2", "resource"),
							Required:            true,
							Attributes: map[string]schema.Attribute{
								"type": schema.StringAttribute{
									MarkdownDescription: EnumValuesDescription("WorkflowAgentGrantResourceV2", "type"),
									Required:            true,
								},
								"id": schema.StringAttribute{
									MarkdownDescription: apischema.Docstring("WorkflowAgentGrantResourceV2", "id"),
									Optional:            true,
								},
							},
						},
						"privileges": schema.SetAttribute{
							MarkdownDescription: apischema.Docstring("WorkflowAgentGrantV2", "privileges"),
							Required:            true,
							ElementType:         types.StringType,
						},
					},
				},
			},
		},
	}
}

// validatePrivateIncidentScope blocks an unrecognised private_incident_scope, or an
// include_private_incidents that contradicts it. The bool is true whenever the scope touches
// private incidents (all or owning_teams), false for none; the API accepts both when they
// agree, so only disagreement errors.
func (r *IncidentWorkflowResource) validatePrivateIncidentScope(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var includePrivate types.Bool
	var scope types.String
	diags := diag.Diagnostics{}
	diags.Append(req.Config.GetAttribute(ctx, path.Root("include_private_incidents"), &includePrivate)...)
	diags.Append(req.Config.GetAttribute(ctx, path.Root("private_incident_scope"), &scope)...)
	resp.Diagnostics.Append(diags...)
	if diags.HasError() {
		return
	}

	scopeSet := !scope.IsNull() && !scope.IsUnknown()
	boolSet := !includePrivate.IsNull() && !includePrivate.IsUnknown()

	if scopeSet && !lo.Contains(privateIncidentScopes, scope.ValueString()) {
		resp.Diagnostics.Append(diag.NewErrorDiagnostic(
			"Invalid private_incident_scope",
			fmt.Sprintf("private_incident_scope must be one of %v, got %q.", privateIncidentScopes, scope.ValueString()),
		))
		return
	}

	if scopeSet && boolSet {
		touchesPrivate := scope.ValueString() != "none"
		if includePrivate.ValueBool() != touchesPrivate {
			resp.Diagnostics.Append(diag.NewErrorDiagnostic(
				"include_private_incidents and private_incident_scope disagree",
				"include_private_incidents is deprecated in favour of private_incident_scope. When both are set they must agree: include_private_incidents is true for the all and owning_teams scopes and false for none. Prefer setting only private_incident_scope.",
			))
		}
	}
}

// validateFormFieldKeys rejects two form fields sharing a key. A key has to be
// unique for `form.<key>` to mean anything, and it's also how we
// correlate a field with its prior id (see formFieldIDPlanModifier), so a
// duplicate would hand the same id to two fields. Unknown keys are skipped
// rather than compared, since they can't be told apart until apply. An entirely
// unknown form_fields (a variable, or another resource) fails conversion into
// the slice, and that failure is skipped rather than reported — the list isn't
// known enough to check yet, and Terraform re-runs validation once it is.
func (r *IncidentWorkflowResource) validateFormFieldKeys(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var fields []IncidentWorkflowFormField
	diags := req.Config.GetAttribute(ctx, path.Root("form_fields"), &fields)
	if diags.HasError() {
		return
	}

	seen := map[string]bool{}
	for _, field := range fields {
		if field.Key.IsNull() || field.Key.IsUnknown() {
			continue
		}

		key := field.Key.ValueString()
		if seen[key] {
			resp.Diagnostics.Append(diag.NewErrorDiagnostic(
				"Duplicate form_fields key",
				fmt.Sprintf("Two form fields share the key %q. Each form field needs its own key, because that's how its value is referenced in the workflow scope as form.%s.", key, key),
			))
			return
		}
		seen[key] = true
	}
}

// toPayloadFormFields builds the form_fields payload.
//
// The list is always sent, even when the attribute is unset. form_fields is part
// of the workflow's own definition, like steps and condition_groups, so config is
// the source of truth: a workflow whose config doesn't mention form fields should
// end up without any. Omitting the key from the body instead would leave whatever
// fields the workflow already had in place, which both strands them outside
// Terraform's control and hands back a state that contradicts a plan of null —
// failing the apply with "Provider produced inconsistent result after apply".
func toPayloadFormFields(fields []IncidentWorkflowFormField) *[]client.WorkflowFormFieldPayloadV2 {
	out := []client.WorkflowFormFieldPayloadV2{}
	for _, field := range fields {
		// A field we haven't applied yet has an unknown id, and one the plan
		// modifier reset has a null id: both mean "create a new field", which the
		// API expects us to signal by leaving id out. ValueStringPointer returns a
		// pointer to "" for an unknown value, which omitempty still encodes as
		// `"id": ""`, so pick the pointer out by hand.
		var id *string
		if !field.ID.IsNull() && !field.ID.IsUnknown() {
			id = field.ID.ValueStringPointer()
		}

		out = append(out, client.WorkflowFormFieldPayloadV2{
			Id:          id,
			Key:         field.Key.ValueString(),
			Title:       field.Title.ValueString(),
			Type:        field.Type.ValueString(),
			Array:       field.Array.ValueBoolPointer(),
			Required:    field.Required.ValueBoolPointer(),
			Description: field.Description.ValueStringPointer(),
		})
	}

	return &out
}

func toPayloadSteps(steps []IncidentWorkflowStep) []client.StepConfigPayloadV2 {
	out := []client.StepConfigPayloadV2{}

	for _, step := range steps {
		out = append(out, client.StepConfigPayloadV2{
			ForEach:       step.ForEach.ValueStringPointer(),
			Id:            step.ID.ValueString(),
			Name:          step.Name.ValueString(),
			ParamBindings: step.ParamBindings.ToPayload(),
		})
	}

	return out
}

// workflowAnnotations is what claims the workflow: the API reads the managed-resource record
// off the annotations this payload carries, so sending none claims nothing.
func workflowAnnotations(unlockInDashboard types.Bool, terraformVersion string) *map[string]string {
	if !shouldClaim(unlockInDashboard) {
		return nil
	}

	return &map[string]string{
		"incident.io/terraform/version": terraformVersion,
	}
}
