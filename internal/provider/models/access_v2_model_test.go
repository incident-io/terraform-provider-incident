package models

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

func TestAccessGroupModelUpdatePayloadClearsDescription(t *testing.T) {
	// The API reads an omitted description as "no description", so a config without one
	// must send none rather than an empty string.
	model := AccessGroupModel{
		Name:        types.StringValue("Platform"),
		Description: types.StringNull(),
	}

	payload := model.ToUpdatePayload()

	assert.Equal(t, "Platform", payload.Name)
	assert.Nil(t, payload.Description)
}

func TestAccessGroupModelCreatePayloadOmitsUnknownSlug(t *testing.T) {
	model := AccessGroupModel{
		Name: types.StringValue("Platform"),
		Slug: types.StringUnknown(),
	}
	assert.Nil(t, model.ToCreatePayload().Slug)

	model.Slug = types.StringValue("platform-team")
	assert.Equal(t, lo.ToPtr("platform-team"), model.ToCreatePayload().Slug)
}

func TestAccessGroupModelPrincipal(t *testing.T) {
	group := client.AccessGroupV2{Id: "01GROUP", Name: "Platform", Slug: "platform", Type: client.AccessGroupV2TypeCustom}
	want := map[string]attr.Value{
		"type": types.StringValue("access_group"),
		"id":   types.StringValue("01GROUP"),
	}

	assert.Equal(t, want, AccessGroupModel{}.FromAPI(group, types.BoolNull()).Principal.Attributes())
	assert.Equal(t, want, AccessGroupDataSourceModel{}.FromAPI(group).Principal.Attributes())
}

func TestAccessGrantModelRoundTrip(t *testing.T) {
	grant := client.AccessGrantV2{
		Id:          "01GRANT",
		Principal:   client.AccessGrantPrincipalV2{Type: client.AccessGrantPrincipalV2TypeAccessGroup, Id: "01GROUP"},
		Resource:    client.AccessGrantResourceV2{Type: client.AccessGrantResourceV2TypeOrganization},
		Permissions: []string{"schedules.create", "rbac_roles.manage"},
	}

	model := AccessGrantModel{}.FromAPI(grant, types.BoolNull())

	assert.Equal(t, "01GROUP", model.Principal.ID.ValueString())
	assert.Equal(t, "organization", model.Resource.Type.ValueString())
	// Privileges come back exactly as they were sent, old names included.
	assert.ElementsMatch(t, []string{"schedules.create", "rbac_roles.manage"}, model.PrivilegesSlice())

	payload := model.ToCreatePayload()
	assert.Equal(t, grant.Principal, payload.Principal)
	assert.Equal(t, grant.Resource, payload.Resource)
	assert.ElementsMatch(t, grant.Permissions, payload.Permissions)
}

func TestAccessGrantModelPrivilegesSliceIsNeverNil(t *testing.T) {
	model := AccessGrantModel{Privileges: types.SetNull(types.StringType)}
	assert.NotNil(t, model.PrivilegesSlice())
}

func TestAccessGrantModelRoundTripOnResource(t *testing.T) {
	grant := client.AccessGrantV2{
		Id:        "01GRANT",
		Principal: client.AccessGrantPrincipalV2{Type: client.AccessGrantPrincipalV2TypeAgentPrincipal, Id: "01AGENT"},
		Resource: client.AccessGrantResourceV2{
			Type: client.AccessGrantResourceV2TypeConnector,
			Id:   lo.ToPtr("01SOURCE"),
		},
		Permissions: []string{"telemetry.query"},
	}

	model := AccessGrantModel{}.FromAPI(grant, types.BoolNull())

	assert.Equal(t, "connector", model.Resource.Type.ValueString())
	assert.Equal(t, "01SOURCE", model.Resource.ID.ValueString())
	assert.Equal(t, grant.Resource, model.ToCreatePayload().Resource)
}

func TestAccessGrantModelOrganizationHasNoResourceID(t *testing.T) {
	// The API returns no ID for the organization, and must be sent none: a null ID reads
	// back as null and is left out of the payload.
	grant := client.AccessGrantV2{
		Id:          "01GRANT",
		Principal:   client.AccessGrantPrincipalV2{Type: client.AccessGrantPrincipalV2TypeAccessGroup, Id: "01GROUP"},
		Resource:    client.AccessGrantResourceV2{Type: client.AccessGrantResourceV2TypeOrganization},
		Permissions: []string{"schedules.create"},
	}

	model := AccessGrantModel{}.FromAPI(grant, types.BoolNull())

	assert.True(t, model.Resource.ID.IsNull())
	assert.Nil(t, model.ToCreatePayload().Resource.Id)
}

func TestValidateAccessGrantResource(t *testing.T) {
	cases := []struct {
		name     string
		resource *AccessGrantResourceModel
		wantErr  string
	}{
		{
			name:     "organization without an id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("organization"), ID: types.StringNull()},
		},
		{
			name:     "organization with an id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("organization"), ID: types.StringValue("01ORG")},
			wantErr:  "Organization grant names an ID",
		},
		{
			name:     "resource with an id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("code_repository"), ID: types.StringValue("01REPO")},
		},
		{
			name:     "resource without an id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("code_repository"), ID: types.StringNull()},
			wantErr:  "Grant has no resource ID",
		},
		{
			name:     "resource with an empty id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("document_set"), ID: types.StringValue("")},
			wantErr:  "Grant has no resource ID",
		},
		{
			// An id from another resource isn't known until apply.
			name:     "resource with an unknown id",
			resource: &AccessGrantResourceModel{Type: types.StringValue("connector"), ID: types.StringUnknown()},
		},
		{
			name:     "unknown type",
			resource: &AccessGrantResourceModel{Type: types.StringUnknown(), ID: types.StringNull()},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var diags diag.Diagnostics
			ValidateAccessGrantResource(tc.resource, path.Root("resource"), &diags)

			if tc.wantErr == "" {
				assert.False(t, diags.HasError(), "unexpected errors: %v", diags)
				return
			}
			if assert.True(t, diags.HasError()) {
				assert.Equal(t, tc.wantErr, diags.Errors()[0].Summary())
			}
		})
	}
}
