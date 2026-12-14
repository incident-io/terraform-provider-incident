package provider

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/apischema"
	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// IncidentWorkflowFailureNotificationConfig is who hears about a failed run. A workflow
// without one uses the organization's defaults.
type IncidentWorkflowFailureNotificationConfig struct {
	ChatChannelIDs        types.Set  `tfsdk:"chat_channel_ids"`
	EmailAddresses        types.Set  `tfsdk:"email_addresses"`
	NotifyAdminsAndOwners types.Bool `tfsdk:"notify_admins_and_owners"`
}

// The API stores addresses trimmed and in lowercase. A set element that reads back
// differently from the config fails the apply, so the config has to match up front.
var lowercaseEmail = regexp.MustCompile(`^[^A-Z\s]+$`)

func failureNotificationConfigAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		MarkdownDescription: "Who we notify when a run of this workflow fails. Leave it out to use your " +
			"organization's defaults: the default failure notification channel, and an email to every admin and owner.",
		Optional: true,
		Attributes: map[string]schema.Attribute{
			"chat_channel_ids": schema.SetAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowFailureNotificationConfigV2", "chat_channel_ids"),
				Optional:            true,
				ElementType:         types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtMost(10),
				},
			},
			"email_addresses": schema.SetAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowFailureNotificationConfigV2", "email_addresses") +
					". Write each address in lowercase.",
				Optional:    true,
				ElementType: types.StringType,
				Validators: []validator.Set{
					setvalidator.SizeAtMost(20),
					setvalidator.ValueStringsAre(
						stringvalidator.RegexMatches(lowercaseEmail, "must be in lowercase, with no spaces"),
					),
				},
			},
			"notify_admins_and_owners": schema.BoolAttribute{
				MarkdownDescription: apischema.Docstring("WorkflowFailureNotificationConfigV2", "notify_admins_and_owners"),
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
		},
	}
}

// toPayloadFailureNotificationConfig always sends a config, because the API keeps the
// current one when the field is left out: removing the block has to say so.
func toPayloadFailureNotificationConfig(config *IncidentWorkflowFailureNotificationConfig) *client.WorkflowFailureNotificationConfigV2 {
	if config == nil {
		return &client.WorkflowFailureNotificationConfigV2{UseOrganizationDefaults: true}
	}
	return &client.WorkflowFailureNotificationConfigV2{
		UseOrganizationDefaults: false,
		ChatChannelIds:          lo.ToPtr(setStrings(config.ChatChannelIDs)),
		EmailAddresses:          lo.ToPtr(setStrings(config.EmailAddresses)),
		NotifyAdminsAndOwners:   lo.ToPtr(config.NotifyAdminsAndOwners.ValueBool()),
	}
}

// buildFailureNotificationConfig reads the config back. An empty list stays null when
// prior left the attribute out, so an omitted attribute shows no diff.
func buildFailureNotificationConfig(
	config client.WorkflowFailureNotificationConfigV2, prior *IncidentWorkflowFailureNotificationConfig,
) *IncidentWorkflowFailureNotificationConfig {
	if config.UseOrganizationDefaults {
		return nil
	}

	var priorChannels, priorEmails types.Set
	if prior != nil {
		priorChannels, priorEmails = prior.ChatChannelIDs, prior.EmailAddresses
	}
	return &IncidentWorkflowFailureNotificationConfig{
		ChatChannelIDs:        buildStringSet(config.ChatChannelIds, priorChannels),
		EmailAddresses:        buildStringSet(config.EmailAddresses, priorEmails),
		NotifyAdminsAndOwners: types.BoolValue(lo.FromPtrOr(config.NotifyAdminsAndOwners, true)),
	}
}

func buildStringSet(values *[]string, prior types.Set) types.Set {
	if values == nil || len(*values) == 0 {
		if prior.IsNull() || prior.IsUnknown() {
			return types.SetNull(types.StringType)
		}
		return types.SetValueMust(types.StringType, []attr.Value{})
	}
	return types.SetValueMust(types.StringType, lo.Map(*values, func(value string, _ int) attr.Value {
		return types.StringValue(value)
	}))
}

func setStrings(set types.Set) []string {
	if set.IsNull() || set.IsUnknown() {
		return []string{}
	}
	return lo.FilterMap(set.Elements(), func(element attr.Value, _ int) (string, bool) {
		str, ok := element.(types.String)
		return str.ValueString(), ok
	})
}
