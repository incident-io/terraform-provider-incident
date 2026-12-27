package provider

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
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
	_ resource.Resource                   = &IncidentAccessGrantResource{}
	_ resource.ResourceWithConfigure      = &IncidentAccessGrantResource{}
	_ resource.ResourceWithImportState    = &IncidentAccessGrantResource{}
	_ resource.ResourceWithValidateConfig = &IncidentAccessGrantResource{}
	_ resource.ResourceWithModifyPlan     = &IncidentAccessGrantResource{}
)

type IncidentAccessGrantResource struct {
	resourceConfigurer
}

func NewIncidentAccessGrantResource() resource.Resource {
	return &IncidentAccessGrantResource{}
}

func (r *IncidentAccessGrantResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_access_grant"
}

func (r *IncidentAccessGrantResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		// The API's own descriptions of grants still say it accepts only access groups on
		// the organization, so this describes the resource in the provider's words.
		MarkdownDescription: "An access grant gives a principal privileges on a resource: the whole " +
			"organization, or one resource in it, such as a telemetry data source or a code repository.\n\n" +
			"A principal holds at most one grant on each resource. Creating a grant that already exists " +
			"adopts it and sets its privileges.\n\n" +
			"You can manage the organization grants of the `admin` and `standard` base groups, but not of " +
			"`owner`. A base group always keeps some privileges, so destroying the organization grant of a " +
			"base group leaves its privileges as they are and only stops Terraform managing them.\n\n" +
			"A principal is an access group or an agent principal. To add to an agent's default access, " +
			"grant to its default agent principal: copy its ID from the dashboard and look it up with the " +
			"`incident_agent_principal` data source. To give one workflow access of its own, create an " +
			"`incident_agent_principal` and attach it to the workflow.\n\n" +
			"Use the `incident_access_privileges` data source to see which privilege names you can grant.",
		Attributes: map[string]schema.Attribute{
			"unlock_in_dashboard": unlockInDashboardAttribute(),
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: apischema.Docstring("AccessGrantV2", "id"),
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"principal": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "Who this grant gives privileges to. Changing it replaces the grant.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: DescribeEnumValues("The kind of principal.", "AccessGrantPrincipalV2", "type"),
						Validators: []validator.String{
							stringvalidator.OneOf(enumValues("AccessGrantPrincipalV2", "type")...),
						},
					},
					"id": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: apischema.Docstring("AccessGrantPrincipalV2", "id"),
					},
				},
			},
			"resource": schema.SingleNestedAttribute{
				Required:            true,
				MarkdownDescription: "What this grant gives privileges on. Changing it replaces the grant.",
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.RequiresReplace(),
				},
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						Required:            true,
						MarkdownDescription: EnumValuesDescription("AccessGrantResourceV2", "type"),
						Validators: []validator.String{
							stringvalidator.OneOf(enumValues("AccessGrantResourceV2", "type")...),
						},
					},
					"id": schema.StringAttribute{
						Optional:            true,
						MarkdownDescription: apischema.Docstring("AccessGrantResourceV2", "id"),
					},
				},
			},
			"privileges": schema.SetAttribute{
				Required:    true,
				ElementType: types.StringType,
				MarkdownDescription: apischema.Docstring("AccessGrantV2", "permissions") +
					" A grant must give at least one privilege.",
				Validators: []validator.Set{
					// A grant with no privileges doesn't exist as far as the API is concerned:
					// it returns 404 for one, so an empty set could never read back.
					setvalidator.SizeAtLeast(1),
				},
			},
		},
	}
}

func (r *IncidentAccessGrantResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var grantResource *models.AccessGrantResourceModel
	if req.Config.GetAttribute(ctx, path.Root("resource"), &grantResource).HasError() {
		return
	}
	models.ValidateAccessGrantResource(grantResource, path.Root("resource"), &resp.Diagnostics)
}

// ModifyPlan fails the plan on a privilege that is neither the name nor an alias of a
// privilege, so a typo shows up at plan rather than as a 422 part-way through an apply.
// It checks only names the plan adds: one already in state was accepted when it was
// applied, and a plan that changes nothing makes no request.
func (r *IncidentAccessGrantResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		return
	}

	var planned types.Set
	if req.Plan.GetAttribute(ctx, path.Root("privileges"), &planned).HasError() || planned.IsNull() || planned.IsUnknown() {
		return
	}
	var prior types.Set
	if !req.State.Raw.IsNull() {
		if req.State.GetAttribute(ctx, path.Root("privileges"), &prior).HasError() {
			return
		}
	}

	added := []string{}
	for _, element := range planned.Elements() {
		privilege, ok := element.(types.String)
		if !ok || privilege.IsNull() || privilege.IsUnknown() {
			continue
		}
		if !prior.IsNull() && !prior.IsUnknown() && slices.Contains(prior.Elements(), element) {
			continue
		}
		added = append(added, privilege.ValueString())
	}
	if len(added) == 0 {
		return
	}

	if r.accessPrivileges == nil {
		r.accessPrivileges = &accessPrivilegeCatalog{}
	}
	known, err := r.accessPrivileges.load(ctx, r.client)
	if err != nil {
		// The API checks the names again at apply, so a failed lookup costs only the early
		// warning.
		resp.Diagnostics.AddWarning("Privileges not checked",
			fmt.Sprintf("Unable to list access privileges to check this grant's privilege names, got error: %s", err))
		return
	}

	for _, privilege := range added {
		if _, ok := known[privilege]; !ok {
			resp.Diagnostics.AddAttributeError(path.Root("privileges"), "Unknown privilege",
				fmt.Sprintf("%q is not the name or alias of an access privilege. The incident_access_privileges "+
					"data source lists the names you can grant.", privilege))
		}
	}
}

func (r *IncidentAccessGrantResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data models.AccessGrantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	result, err := r.client.AccessGrantsV2CreateWithResponse(ctx, data.ToCreatePayload())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create access grant, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create access grant: unexpected response from API (status %s)", result.Status()))
		return
	}
	grant := result.JSON200.AccessGrant

	if shouldClaim(data.UnlockInDashboard) {
		claimResource(ctx, r.client, grant.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAccessGrant, r.terraformVersion)
	}

	tflog.Trace(ctx, fmt.Sprintf("created an access grant with id=%s", grant.Id))

	state := models.AccessGrantModel{}.FromAPI(grant, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAccessGrantResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data models.AccessGrantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// The API answers 404 for a grant whose privileges were all removed, as well as for one
	// whose group was deleted, so either way the next apply creates it again.
	grant, notFound, err := r.show(ctx, data.ID.ValueString())
	if notFound {
		tflog.Warn(ctx, fmt.Sprintf("Access grant with ID %s not found: removing from state.", data.ID.ValueString()))
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read access grant, got error: %s", err))
		return
	}

	state := models.AccessGrantModel{}.FromAPI(*grant, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAccessGrantResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data models.AccessGrantModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Editing the privileges keeps the grant's ID.
	result, err := r.client.AccessGrantsV2UpdateWithResponse(ctx, data.ID.ValueString(), data.ToUpdatePayload())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update access grant, got error: %s", err))
		return
	}
	if result.JSON200 == nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update access grant: unexpected response from API (status %s)", result.Status()))
		return
	}
	grant := result.JSON200.AccessGrant

	if shouldClaim(data.UnlockInDashboard) {
		claimResource(ctx, r.client, grant.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAccessGrant, r.terraformVersion)
	} else {
		unclaimResource(ctx, r.client, grant.Id, &resp.Diagnostics,
			client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAccessGrant)
	}

	state := models.AccessGrantModel{}.FromAPI(grant, data.UnlockInDashboard)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *IncidentAccessGrantResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data models.AccessGrantModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, err := r.client.AccessGrantsV2DestroyWithResponse(ctx, data.ID.ValueString())
	if err == nil {
		return
	}

	httpErr := client.HTTPError{}
	if errors.As(err, &httpErr) {
		switch {
		case httpErr.StatusCode == 404:
			return

		// Some organization grants can't stop existing: a base group always keeps some
		// privileges, so the API refuses to destroy its grant. Hand the grant back to the
		// dashboard instead, which is what removing it from Terraform means for a grant
		// that has to stay.
		case httpErr.StatusCode == 422 && data.Resource != nil &&
			data.Resource.Type.ValueString() == string(client.AccessGrantResourceV2TypeOrganization):
			unclaimResource(ctx, r.client, data.ID.ValueString(), &resp.Diagnostics,
				client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAccessGrant)
			resp.Diagnostics.AddWarning(
				"Organization grant left in place",
				fmt.Sprintf("incident.io refused to remove access grant %s, as it does for the grant of a base "+
					"access group, which always keeps some privileges. The grant keeps its current privileges "+
					"and is no longer managed by Terraform.\n\nThe API said: %s", data.ID.ValueString(), err),
			)
			return
		}
	}

	resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete access grant, got error: %s", err))
}

func (r *IncidentAccessGrantResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	grant, notFound, err := r.show(ctx, req.ID)
	if notFound {
		resp.Diagnostics.AddError("Access Grant Not Found", fmt.Sprintf("No access grant with ID %q exists.", req.ID))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read access grant, got error: %s", err))
		return
	}

	claimResourceOnImport(ctx, r.client, grant.Id, &resp.Diagnostics,
		client.ManagedResourcesCreateManagedResourcePayloadV2ResourceTypeAccessGrant, r.terraformVersion,
		r.markImportedAsManaged)

	state := models.AccessGrantModel{}.FromAPI(*grant, types.BoolNull())
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// show fetches an access grant, and reports separately whether it no longer exists.
func (r *IncidentAccessGrantResource) show(ctx context.Context, id string) (*client.AccessGrantV2, bool, error) {
	result, err := r.client.AccessGrantsV2ShowWithResponse(ctx, id)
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

	return &result.JSON200.AccessGrant, false, nil
}
