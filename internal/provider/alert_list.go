package provider

import (
	"context"
	"iter"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/incident-io/terraform-provider-incident/v6/internal/apischema"
)

// alertListFilter is the config of a list block for alert rules or grouping preferences.
type alertListFilter struct {
	Kind   types.String `tfsdk:"kind"`
	TeamID types.String `tfsdk:"team_id"`
}

// alertListSchema filters by the kind and team that definition's list endpoint takes.
func alertListSchema(definition string) listschema.Schema {
	return listschema.Schema{
		Attributes: map[string]listschema.Attribute{
			"kind": listschema.StringAttribute{
				Optional:            true,
				MarkdownDescription: apischema.DescribeEnumValues("List only this kind. Leave it out to list every kind.", definition, "kind"),
				Validators: []validator.String{
					stringvalidator.OneOf(apischema.EnumValues(definition, "kind")...),
				},
			},
			"team_id": listschema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "List only the team with this catalog entry ID.",
			},
		},
	}
}

// alertListPageSize is the most the list endpoints serve in one page.
const alertListPageSize = 250

// listAlertResults walks every page that fetch serves, pushing one result per item until the
// pages run out, the limit is reached or Terraform stops reading.
func listAlertResults[T any](
	ctx context.Context, req list.ListRequest, fetch func(pageSize int64, after *string) ([]T, *string, error),
	resultFor func(T) (id, displayName string, state any),
) iter.Seq[list.ListResult] {
	return func(push func(list.ListResult) bool) {
		var after *string
		pushed := int64(0)
		// A limit of zero or less sets no cap.
		pageSize := int64(alertListPageSize)
		if req.Limit > 0 {
			pageSize = min(req.Limit, pageSize)
		}
		for {
			items, next, err := fetch(pageSize, after)
			if err != nil {
				var diags diag.Diagnostics
				diags.AddError("Client Error", err.Error())
				push(list.ListResult{Diagnostics: diags})
				return
			}

			for _, item := range items {
				id, displayName, state := resultFor(item)
				result := req.NewListResult(ctx)
				result.DisplayName = displayName
				result.Diagnostics.Append(result.Identity.SetAttribute(ctx, path.Root("id"), id)...)
				if req.IncludeResource {
					result.Diagnostics.Append(result.Resource.Set(ctx, state)...)
				}
				pushed++
				if !push(result) || pushed == req.Limit {
					return
				}
			}

			if next == nil {
				return
			}
			after = next
		}
	}
}
