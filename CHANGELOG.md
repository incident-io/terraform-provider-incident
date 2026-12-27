## Unreleased

- Add the `incident_access_group` resource, which manages custom access groups, and the `incident_access_group` data source, which looks up any group, including the `owner`, `admin` and `standard` base groups. Both have a `principal` attribute to use as the `principal` of an `incident_access_grant`. See the docs for the [resource](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/access_group) and the [data source](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/access_group). (#707, #754)
- Add the `incident_access_privileges` data source, which lists the privileges an access grant can give. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/access_privileges). (#707)
- Add the `incident_access_grant` resource, which gives an access group or agent principal privileges on the whole organization or on one resource in it, such as a connector or a code repository. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/access_grant). (#707, #752)
- Accept `code_viewer`, `access_groups_manage`, `access_grants_manage` and `agent_principals_manage` in `role_names` on `incident_api_key`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/api_key). (#752, #757)
- Accept `create_retro_incident_channel` as an `element_type` on the `incident_incident_form` resource and data source. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/incident_incident_form). (#752)
- Add the `incident_agent_principal` resource, which manages an agent principal: access of its own for a kind of agent, on top of that agent's default access. Give it privileges with `incident_access_grant`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/agent_principal). (#758)
- Add the `incident_agent_principal` data source, which looks up an agent principal by ID, including one made in the dashboard. Its `principal` attribute names it as the `principal` of an `incident_access_grant`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/agent_principal). (#757)
- Add `agent_principal_id` to the `incident_workflow` resource and data source, which attaches an `incident_agent_principal` so the workflow's agent steps hold its access on top of the Workflows agent's. Leave it out to keep the workflow's current agent principal: existing configs plan no change. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/workflow). (#759)

## v7.16.0

- Add a [Migrating from alert routes to alert rules](https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-from-alert-routes) guide: import your rules from the dashboard's export, move each `incident_team_grouping_preference` to `incident_alert_grouping_preference`, and take each `incident_alert_route` out of Terraform without destroying it. (#748)
- Add `is_private` to `escalate` actions on `incident_alert_rules`, to page privately. It defaults to `false`, so leaving it out of the config pages publicly. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_rules). (#720)
- Remove `investigate` from the `type` values of an action on `incident_alert_rules`. The API no longer accepts it, so a config that names it now fails at plan rather than at apply: remove the action. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_rules). (#720)
- Add `enabled` to `block` on `incident_alert_rules`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_rules). (#720)
- Add the `incident_alert_rules` and `incident_alert_grouping_preference` list resources, so on Terraform 1.14 or later `terraform query -generate-config-out=<file>` writes a resource and an import block for each existing set of alert rules or grouping preference. See the docs for [`incident_alert_rules`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/list-resources/alert_rules) and [`incident_alert_grouping_preference`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/list-resources/alert_grouping_preference). (#720)
- Add resource identity to `incident_alert_rules` and `incident_alert_grouping_preference`, so on Terraform 1.12 or later an `import` block can name one with `identity = { id = "..." }` as well as `id`. See the docs for [`incident_alert_rules`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_rules#import) and [`incident_alert_grouping_preference`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_grouping_preference#import). (#719)
- Fix the deprecation warning on `incident_schedule_beta`, `incident_schedule_rotation_beta`, `incident_escalation_path_beta`, `incident_alert_source_beta` and `incident_alert_source_attribute_beta`. Its `moved` block named an example resource rather than yours, so pasting it planned a destroy and a create instead of a rename; it now names `<name>` for you to replace. (#719)

## v7.15.0

- Fix `incident_alert_route`, `incident_alert_grouping_preference` and `incident_team_grouping_preference` turning AI grouping off on every apply when the config leaves `ai_enabled` out, which undid AI grouping turned on in the dashboard. Leaving it out now keeps the current value. A new route or preference still has AI grouping off. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_route). (#745)
- Add `failure_notification_config` to the `incident_workflow` resource and data source. It sets which Slack channels and email addresses are told when a run fails, and whether admins and owners are emailed. Leave it out to use your organization's defaults. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/workflow). (#742)

## v7.14.0

- Deprecate escalation priority and notification urgency on `incident_escalation_path` and `incident_escalation_path_template`. Priority on escalations has been replaced with escalation urgency, and notification urgency has been renamed to interruption level. Accordingly, `priority_one_of` on branches and (notification) `urgency` on targets have been deprecated. Configs that use them keep working unchanged. See the docs for [`incident_escalation_path`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path) and [`incident_escalation_path_template`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path_template). (#712, #717)
  - Replace `priority_one_of` with `urgency_one_of` on branches. Any priorities created before the switch to escalation urgency will have a corresponding urgency with the same ID.
  - Replace (notification) `urgency` on targets with `interruption_level`. It accepts the same `high` / `low` values.
  - The above changes must be applied to each escalation path or template all at once, a path or template which mixes them will be rejected.
  - The `incident_escalation_path` and `incident_escalation_path_template` data sources set `urgency_one_of` for a path or template that branches on urgency, and set `interruption_level` on every target.
- Deprecate notification urgency on `incident_policy`. Notification urgency has been renamed to interruption level. Accordingly, `high_urgency` and `low_urgency` in `on_call_readiness` have been deprecated. Configs that use them keep working unchanged. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/policy). (#723)
  - Replace `high_urgency` with `high_interruption_level`, and `low_urgency` with `low_interruption_level`. They take the same rules.

## v7.13.0

- Add `alertmanager_options` to the `incident_alert_source` resource and data source. Its `one_alert_per_group` sets whether an Alertmanager source creates one alert per Alertmanager group, or one alert for each alert that fires. Leave the block out to keep the setting chosen in the dashboard. A new source groups alerts. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#711)
- Fix `incident_schedule_rotation` changing who is on call when you edit another attribute, like `name`, after a phased `rollout`: an update now leaves `first_interval_starts_at` out unless you changed it. (#709)
- Fix `incident_escalation_path` and `incident_escalation_path_template` rejecting a branch whose `then` names a sequence with no nodes, which is how an imported path that stops when the condition matches is written. Such a sequence now ends the escalation path. (#708)

## v7.12.0

- Fix `incident_status_page_structure` failing to plan with a "Value Conversion Error" when `items`, or a group's `components`, is built from a variable. (#701)
- Add the `incident_alert_grouping_preference` resource, which manages the organisation's default alert grouping or one team's, including branches that group alerts differently by condition. It replaces `incident_team_grouping_preference`, which is now deprecated: move to it with a `moved` block. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_grouping_preference). (#691)
- Add the `incident_alert_rules` resource, which manages an organisation's required or default alert rules, or one team's. Import existing required and default rules to manage them: destroying one empties it and hands it back to the dashboard. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_rules). (#688)
- Internal: Update `golang.org/x/sync` to 0.25.0 (#677) and `actions/setup-go` to 7.1.0 (#692).

## v7.11.0

- Add `ai_titles_enabled` to the `incident_alert_source` resource and data source, which gives alerts from the source an AI-improved title. Leave it unset to keep the current value. A new source has AI titles off. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#689)
- Add `ai_instructions` to `incident_alert_route`'s `grouping_config.default` and `incident_team_grouping_preference`'s `default.settings`, which tells AI grouping how to group alerts. AI grouping instructions are in beta, so contact us if you'd like them turned on. Leave it out to have no instructions: removing it clears any instructions set in the dashboard. See the docs for [alert routes](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_route) and [team grouping preferences](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/team_grouping_preference). (#689)

## v7.10.0

- Add `expires_at` to the `incident_api_key` resource and data source, which gives a key an expiry date. Changing it on an existing key needs a change to `token_version` in the same plan, because incident.io only changes a key's expiry when it rotates the key. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/api_key). (#694)

## v7.9.0

- Add `sns_options` to the `incident_alert_source` resource and data source, which sets how an SNS alert source deduplicates messages into alerts: `message_id` (one alert per message), `automatic` (one alert per CloudWatch alarm, Inspector or GuardDuty finding, or AWS Health event) or `custom` (a JSON path into the payload, set with `deduplication_key_path`). Leave the block out to keep the strategy chosen in the dashboard. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#676)

## v7.8.0

- Add `incident_catalog_entry_aliases` and `incident_catalog_entry_attribute_value`, which add custom aliases and your own attribute values to a catalog entry that something else owns, such as one incident.io syncs for a schedule, escalation path or user. Neither ever creates or deletes the entry. See the docs for [`incident_catalog_entry_aliases`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/catalog_entry_aliases) and [`incident_catalog_entry_attribute_value`](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/catalog_entry_attribute_value). (#668)
- `incident_catalog_type_attribute` no longer fails an apply when someone changes the same catalog type's schema at the same time, for example in the dashboard. (#668)
- Update dependencies: `oapi-codegen/runtime` 1.8.0 (#663), `oapi-codegen/v2` 2.8.1 (#665), `kin-openapi` 0.152.0 (#664) and `goreleaser-action` 7.3.0 (#657).

## v7.7.1

- Build with Go 1.27.3, which fixes CVE-2026-111943 in `crypto/x509`.

## v7.7.0

- Add the `incident_alert_route` data source, which reads an alert route by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/alert_route). (#645)
- Add the `incident_escalation_path_template` data source, which reads an escalation path template by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/escalation_path_template). (#646)
- Add the `incident_maintenance_window` data source, which reads a maintenance window by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/maintenance_window). (#647)

## v7.6.1

- Add `auto_run_mode` to the `incident_workflow` resource and data source. Set it to `confirm_before_running` to make a workflow ask for confirmation in the incident channel before it runs. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/workflow). (#650)

## v7.6.0

- Add the `incident_incident_form` resource, which manages an incident form as one resource: its elements in display order, with their conditions and defaults, and the expressions they reference. The organisation's default forms can't be created or deleted, so import one to manage it. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/incident_incident_form). (#637)
- Add the `incident_incident_form` data source, which reads a form by `id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/incident_incident_form). (#637)

## v7.5.0

- Add the `incident_status_page_component` resource, which manages a status page component: something a page reports the status of, placed on pages with `incident_status_page_structure`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/status_page_component). (#635)
- Add the `incident_status_page_component` data source, which looks up a component by `id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/status_page_component). (#635)
- Add the `incident_status_page_structure` resource, which manages which components a standalone status page shows, in what order, how they are grouped, and how each is displayed. A group keeps its ID while it keeps its name. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/status_page_structure). (#639, #641)
- Add the `shift_conflict` block to `incident_policy`, which makes a shift-conflict policy that flags anyone on call in two or more places at once. Like `vacation_conflict` it takes no configuration, so set it to `{}`, and its reminders go in `assignment_rules` without `bindings`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/policy). (#629)
- Add `ai_enabled` to `incident_alert_route`'s `grouping_config.default` and `incident_team_grouping_preference`'s `default.settings`, which groups similar looking alerts with AI. AI alert grouping is in beta, so contact support for access; it defaults to `false`, and needs the team alert attribute as the only grouping key; see the docs for [alert routes](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_route) and [team grouping preferences](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/team_grouping_preference). (#631)

## v7.4.0

- Add reminders to `on_call_readiness` and `vacation_conflict` policies on `incident_policy`. Set them in `assignment_rules` and leave out `bindings`, since these types always assign the user the finding is about. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/policy). (#628)
- Add the `incident_status_page` data source, which looks up a status page by `id` or `name` and reports its `description` and `public_url`. Status pages are created in the dashboard, so this is how configuration references one. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/status_page). (#626)
- Fix `incident_escalation_path` and `incident_escalation_path_template` rejecting a `loop` followed by an `escalation_path` node, which reassigns the escalation once the loop has run out of repeats. The API already accepted this; see the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path). (#624)

## v7.3.0

- Add the `incident_announcement_rule` resource, which manages an announcement rule: which incidents are announced, and the Slack or Microsoft Teams channels they're posted into. An API key can only manage a rule whose `private_incident_scope` is `none`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/announcement_rule). (#619)
- Add the `incident_announcement_template` resource, which manages the fields and actions an announcement post shows, with rich text written as markdown and incident variables as `{{name}}`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/announcement_template). (#619)
- Add the `incident_announcement_rule` and `incident_announcement_template` data sources, which look up a rule or template by `id` or `name`. See the docs for the [rule](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/announcement_rule) and [template](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/announcement_template). (#619)

## v7.2.1

- Fix `incident_escalation_path_template` rejecting a target with a rota-scoped `schedule_mode` and no `selected_rota_id`, even when it binds to an expression that picks the rotation. Templates that target a rotation, including ones exported from the dashboard, can now be applied. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path_template). (#620)
- Accept `logzio` as a `source_type` on `incident_alert_source`. (#618)

## v7.2.0

- Add the `incident_pay_config` resource, which manages an on-call pay config: a base rate, plus the weekly and one-off rules that override it. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/pay_config). (#616)
- Add the `incident_pay_config` data source, which looks up a pay config by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/pay_config). (#616)

## v7.1.1

- Fix `incident_alert_route` failing to apply with "Provider produced inconsistent result after apply" when `owning_team_ids` is set to an empty list, on both the current and the deprecated schema. Anyone who worked around this with `ignore_changes` or a placeholder team can drop it. (#609)
- Fix the `incident_user` data source leaving `id` null when mocked with `override_data` in `terraform test`: `id`, `email` and `slack_user_id` are now computed as well as optional, so the lookup attributes a configuration doesn't set are read back like any other attribute. (#604)
- Fix `incident_alert_route` failing to plan with "Value Conversion Error" on `incident_template.name.value` when the route sets `incident_config.enabled = false` and gives `incident_template.name` no binding. A regression in v6.12.0. Fixed on the v6 line too. (#605, #612)

## v7.1.0

- Add `unlock_in_dashboard` to every claimable resource, which manages the resource without claiming it so it stays editable in the dashboard. Pair it with `ignore_changes`, or the next apply reverts those dashboard edits. (#601)
- Add the `incident_escalation_path_template` resource, which manages a parameterised escalation path that many paths can be built from. Editing a template changes every path built from it. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path_template). (#589)
- `incident_escalation_path` can now build a path from a template: set `kind = "templated"` and `template_id`, and bind the template's params in `param_bindings` instead of `start`/`sequences`. The data source reports these too. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path). (#589)
- Add the `incident_team_grouping_preference` resource, which sets how a team's alerts are grouped across the alert routes they match, ahead of each route's own `grouping_config`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/team_grouping_preference). (#591)
- Fix `incident_alert_route` showing a perpetual diff on `escalation_config.when_alert_joins_group` when the route's own grouping is disabled, so a route works alongside a team grouping preference. (#590)

## v7.0.0

- **Breaking**: the `_beta` resources lose their suffix — `incident_alert_source`, `incident_alert_source_attribute`, `incident_escalation_path`, `incident_schedule` and `incident_schedule_rotation` are now what the `_beta` resources were, and the v6 resources of those names are removed. The `_beta` names still work but warn on every plan and go in v8; upgrading off the v6 schemas keeps your state but needs your configuration rewritten. See the [Migrating to v7](https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-to-v7) guide. (#583)
- **Breaking**: the `incident_alert_source` data source now returns a source in the same shape as the resource — `template` is replaced by `title`, `description`, `priority`, `visible_to_teams`, `is_private` and `named_expression` — and looks up by `name` as well as `id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/alert_source). (#586)
- **Breaking**: the plural data sources `incident_alert_sources`, `incident_catalog_entries`, `incident_incident_types` and `incident_schedule_replicas` are removed. Use the singular `incident_alert_source`, `incident_catalog_entry`, `incident_incident_type` and `incident_schedule_replica`, which look up by the ID or name you have and fail loudly on no match or more than one; the `incident_catalog_entries` resource is unaffected. (#587)
- Add the `incident_incident_type` data source, which looks up a single incident type by `id` or `name`, replacing `incident_incident_types`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/incident_incident_type). (#587)
- The Go module path is now `github.com/incident-io/terraform-provider-incident/v7`. (#583)
- Add a [Migrating to v7](https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-to-v7) guide, covering both upgrade paths: off the `_beta` names (a `moved` block per resource) and off the v6 schemas (state carries over, configuration rewritten). (#573, #585)
- Internal: cover the v6-to-v7 state carryover with acceptance tests. (#584)

## v6.13.0

- `incident_schedule_beta`, `incident_escalation_path_beta` and `incident_alert_source_beta` now accept a `moved` block from the v6 resource each replaces, so you can migrate onto them in a reviewable plan rather than a manual `terraform state rm` and re-import. Plan before applying: the resources that split out (a schedule's rotations, an alert source's attributes) are imported alongside the move, and an escalation path's sequence names and a level's `ack_mode` default can plan a change — each resource's page documents the move it accepts. (#580)
- Add `force_destroy` to `incident_maintenance_window`, which lets a destroy end a window that is still active. Without it such a destroy fails; with it the window ends immediately without running its `resolve_on_end` and `reroute_on_end` actions. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/maintenance_window). (#570)
- `incident_api_key` and `incident_secret` now claim the key or secret they manage, so the dashboard shows it as Terraform-synced and no longer offers to edit it or overwrites your changes on the next apply. This needs a version of incident.io that knows `api_key` and `secret` as managed-resource types, otherwise the claim is rejected and the apply reports it. (#566)
- Fix `incident_catalog_type` being replaced, and losing its entries, whenever another attribute changed.
- Fix `incident_catalog_type_attribute` making an array attribute scalar when `array` is omitted.
- Fix `navigate` in expressions, which never resolved against a catalog attribute.
- Add `attribute_type` to `incident_catalog_type` and its data source, for typing attributes and expressions.
- Fix the documented examples that didn't apply. (#569)
- Syntax-highlight the Terraform snippets in resource descriptions, which the registry rendered as plain text, and remove the stray non-breaking spaces in the `incident_alert_source` example. (#581)
- Internal: return diagnostics naming the offending attribute instead of panicking on the request path for `incident_catalog_entry`, `incident_catalog_entries` and `incident_catalog_type_attribute`, and forbid `panic` outside tests via `golangci-lint`. (#514)
- Internal: cover setting an alert's priority from an expression with acceptance tests, on `incident_alert_source` and `incident_alert_source_beta`. (#534)

## v6.12.0

- Add `rank` to `incident_status`, which sets where a status sits within its category so several statuses created in one apply no longer race for the same rank. Ranks are unique within a category but needn't be consecutive. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/status). (#562)
- Fix the `incident_status` example, which created a `category = "closed"` status the API won't accept; it now shows two active statuses ordered by rank. (#562)
- Add the `incident_api_key` resource, for managing an API key and its account- and team-scoped roles. The token is returned only on create and rotation, is stored as the sensitive `token` attribute, and is rotated by bumping `token_version`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/api_key). (#559)
- Add the `incident_api_key` data source, which looks up a key by `id` or `name` and reports its roles and timestamps but never a token. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/api_key). (#559)
- Add the `incident_secret` resource, for managing a secret a workflow can reference. Its value is write-only, set through `value_wo` (Terraform/OpenTofu 1.11+) and rotated by bumping `value_wo_version`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/secret). (#557)
- Add the `incident_secret` data source, which looks up a secret by `id` or `name` and reports `version` and `last_four_chars` but never its value. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/secret). (#557)
- Reject an `incident_secret` name longer than 1024 bytes at plan time, rather than failing part way through an apply. The limit is on bytes, so multi-byte characters reach it sooner. (#560)
- Document using an `incident_secret` in a workflow: the resource page now has an example wiring one into a `webhook.send` step, both as a substituted header value and as the step's signing secret. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/secret). (#560)
- Add the `incident_schedule_replicas` data source, which lists a schedule's replicas by `schedule_id` — use it to find replica IDs for import. To look up one replica by ID, keep using `incident_schedule_replica`. (#555)
- Add the `incident_schedule_sync_target` data source, which looks up a sync target (a Slack user group schedules sync to) by `id` or `slack_user_group_id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/schedule_sync_target). (#554)
- Add the `incident_schedule_sync_rule` data source, which looks up a sync rule by `schedule_id` and `id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/schedule_sync_rule). (#554)
- Add the `incident_ip_allowlist` data source, which reads the organisation's IP allowlist — whether it's enabled and the IPs or CIDR prefixes allowed to reach the dashboard, API and mobile app. There is no matching resource. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/ip_allowlist). (#553)
- Add the `incident_severity` data source, which looks up a severity by `id` or `name` and returns its description and rank. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/severity). (#548)
- Add the `incident_incident_template` data source, which looks up an incident template by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/incident_incident_template). (#540)
- Add the `incident_alert_source` data source, which looks up a single alert source by `id`. To list or filter sources, keep using `incident_alert_sources`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/alert_source). (#542)
- Add the `incident_escalation_path_beta` data source, which looks up an escalation path by `id` or `name` in the same flat `sequences` shape as the resource. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/escalation_path_beta). (#550)
- Add the `incident_alert_source_attribute_beta` data source, which looks up one alert source attribute binding by `alert_source_id` and `alert_attribute_id`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/alert_source_attribute_beta). (#550)
- Add `disabled` to `incident_alert_source` and `incident_alert_source_beta`, which pauses and resumes a heartbeat alert source. Only heartbeat sources support it; setting it on any other `source_type` is rejected at plan time. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#556)
- Add `fixed_team_id` to `incident_alert_source` and `incident_alert_source_beta`, which attributes every alert from the source to a fixed team instead of deriving it per alert from the payload. The team must exist and your organisation needs a team alert attribute configured. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#535)
- Add `filter_condition_groups` to `incident_alert_source` and `incident_alert_source_beta`, which drops an incoming event before it becomes an alert unless it matches the given conditions, using the same `conditions` shape as `incident_alert_route`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#549)
- Add `reminder_cadence_before` and `reminder_cadence_after` to an `incident_policy`'s `assignment_rules`, which send a recurring reminder repeating `daily` or `weekly` until the finding is resolved. Managing such a policy from Terraform no longer turns its reminders off. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/policy). (#541)
- `due_date_config` is now required on an `incident_policy`'s `follow_up`, `debrief` and `post_mortem` blocks. A config that omitted it created a policy that then failed on its next apply; the plan now catches it. Add a `due_date_config` to any such block. (#539)
- Fix `Received unknown value, however the target type cannot handle unknown values` on an `incident_escalation_path` whose `if_else` condition binds a value not settled until apply — one built from a resource created in the same run, or chosen by a ternary or `for` expression. `array_value`, `value` and `values` now hold an unsettled value wherever a binding appears. (#552)

## v6.11.0

- Add the `incident_incident_template` resource, which manages an incident template. Incident templates determine how an incident is created from an alert, and have been split out of alert routes, where they lived previously. (#524)
- Add `incident_config.incident_template` to `incident_alert_route`, which points a route at a standalone `incident_incident_template` instead of defining the template inline under `incident_config.template`, which is deprecated. Routes may not reference a standalone template and have an inline template simultaneously. For more information on migrating to standalone templates, read [our docs](https://docs.incident.io/alerts/incident-templates). (#525)

## v6.10.0

- Add `fixed_filter` to `incident_custom_field` and its data source, which restricts a catalog-backed field's options to a fixed set of catalog entries chosen up front, as an alternative to `filter_by`. A field has one filter or the other, so setting both is rejected at plan time; see the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/custom_field). (#529)
- Add the `incident_policy` resource, which manages the policies that encode how your organisation handles incidents. A policy's type comes from the single config block it carries — `follow_up`, `debrief`, `post_mortem`, `schedule`, `on_call_readiness` or `vacation_conflict` — so swapping the block replaces the policy; see the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/policy). (#528)
- Add the `incident_policy` data source, which looks up an existing policy by `id` or `name`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/policy). (#528)
- Add the `incident_incident_timestamp` data source, which looks up an existing incident timestamp by `id` or `name` — timestamps can't be created from Terraform, so this is how you get hold of one's ID. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/incident_incident_timestamp). (#526)

## v6.9.0

- Add `value_literal`, `value_reference`, `expression_ref` and `values` as shorthands for a param binding's value, wherever bindings appear. `param_bindings = [{ value = { reference = "incident.url" } }]` becomes `param_bindings = [{ value_reference = "incident.url" }]`; `value` and `array_value` keep working, and setting more than one form is rejected at plan time. (#508)
- Add `concatenate` to expression operations, which adds the values behind another reference to the current value. Configs using it previously failed to apply. (#507)
- Fix `Provider produced inconsistent result after apply` on `incident_alert_source` when a template expression uses an operation alias such as `one_of`. The API returns the canonical name, and the provider stored that instead of what the config wrote. (#508)
- Expose `rank` on the `incident_status` data source, so a lookup by `id` or `name` returns where a status sits in its category and you can sort or compare statuses without a second call. (#501)
- Look `incident_incident_role` up by `name` as well as `id`, so you no longer have to pin a role ID that differs between workspaces. Set exactly one of the two; setting both is rejected at plan time. (#490)
- Make the provider importable as a Go library through a new `shim` package, for downstream tools such as the Pulumi bridge; the Go module path is now `github.com/incident-io/terraform-provider-incident/v6`. (#509)

## v6.8.0

- Add `rate_limit_sharding` to `incident_alert_source` and `incident_alert_source_beta`, which splits a source's ingest rate limit into per-value buckets so one noisy sender can't exhaust the source for everyone else. Not every source type supports it, and a shard key set on one that doesn't is rejected at plan time; see the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source). (#494)

## v6.7.1

- Fix `incident_schedule` failing with `Provider produced inconsistent result after apply` when a rotation's `effective_from` or `handover_start_at` is written as anything other than a UTC second-precision timestamp — for example the dashboard's Terraform export, or an offset like `2026-04-10T19:00:00-04:00`. The provider now keeps the timestamp exactly as your config writes it whenever it means the same moment the API returns. (#498)
- Fix `incident_schedule` planning a change on every run when a config spells a rotation's versions as separate `rotations` entries sharing an `id`. That is now rejected at `plan` time, pointing you to list the versions under the rotation's `versions` attribute instead. (#498)

## v6.7.0

- Add the `incident_status` data source, which looks up an incident status by `id` or `name`, letting you reference the statuses incident.io manages for you (such as Triage or Closed) that can't be created as an `incident_status` resource. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/status). (#489)
- Add the `incident_workflow` data source, which reads an existing workflow by `id` and returns its full definition, so you can reference a workflow built in the dashboard from elsewhere in your config without importing it. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/workflow). (#487)
- Add `mark_imported_resources_as_managed` to the provider, which controls whether an import claims the resource as Terraform-managed — a write that otherwise happens during `plan`. Defaults to `true` (existing behaviour); set it to `false` to keep plans read-only. (#495)
- Document the accepted values of every enum-backed attribute in the registry docs, such as `source_type` on `incident_alert_source` and `type` on `incident_escalation_path` targets, generated from the API schema so the lists can't drift. (#496)
- Document `owning_team_ids` on `incident_workflow` with an example showing a team-owned workflow whose team ID is resolved through the catalog by name. (#491)

## v6.6.0

- Add the `escalation_path` node type to `incident_escalation_path` and `incident_escalation_path_beta`, letting a node hand escalation over to another path and letting paths that already use such a node be imported. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path). (#484)

## v6.5.0

- Add the `cast` operation to `expressions` on `incident_alert_route`, `incident_alert_source` and `incident_workflow`, so expressions that cast a value now apply. (#482)
- Add `form_fields` to `incident_workflow`, letting you define the fields shown when someone manually triggers the workflow. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/workflow). (#481)

## v6.4.1

- Document `next_on_call` as a valid `sync_type` on `incident_schedule_sync_rule`, which syncs to the people on the next upcoming shift. (#476)
- Correct the documented description of `auto_resolve_incident_alerts` on `incident_alert_source` and `incident_alert_source_beta`, which controls whether alerts keep counting down to auto-resolve while attached to an incident and has no effect without `auto_resolve_timeout_minutes`. (#478)

## v6.4.0

- Add the `incident_escalation_path_beta` resource, which writes an escalation path as a flat map of named sequences that can branch to any depth. It is beta, so its schema may still change in backwards-incompatible ways; `incident_escalation_path` is unchanged, and you should not point both at the same path. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/escalation_path_beta). (#474)
- Validate `incident_escalation_path` against the API at plan time, so a config the API would reject — such as a target missing its `selected_rota_id` — fails the plan with the API's own message instead of part way through an apply. A valid but inert config, like an `if_else` branch with no nodes, comes back as a warning. (#472)

## v6.3.0

- Fix `incident_user` lookups by `email` failing with "Multiple users found" when several users share an email, resolving to the single active user instead — so a deactivated merge leftover alongside a live SSO account no longer breaks an apply. The plan warns and names the user it picked; set `id` or `slack_user_id` to choose one yourself. (#456)

## v6.2.1

- Fix `incident_alert_source_beta` showing a perpetual diff on `title` and `description` after importing a source created in the dashboard. (#462)

## v6.2.0

- Add the `incident_alert_source_beta` and `incident_alert_source_attribute_beta` resources, which split an alert source from the attribute bindings it populates so each binding has its own lifecycle. Beta: their schemas may change incompatibly while the design settles; the existing `incident_alert_source` is unchanged. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/alert_source_beta). (#459)
- Add the `incident_rich_text` data source, which builds a rich text document from markdown for fields that store a document rather than a `{{ }}` template, such as the new resources' `title` and `description`. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/data-sources/rich_text). (#459)

## v6.1.2

- Validate an `incident_alert_source`'s template at plan time, so an unresolvable reference or unsupported merge strategy fails the plan rather than part way through an apply. Values not known until apply are left alone, and the plan warns rather than fails when the check can't run. (#452)

## v6.1.1

- Fix `incident_alert_route` wrongly requiring deprecated v2 attributes
  (`incident_template` etc.) when the resource is driven by `for_each`/`count`.

## v6.1.0

- Add optional `retry_config` to `incident_escalation_path` levels, allowing you
  to configure repeated notifications on a single level.

## v6.0.1

- Warn at plan time when an edit to an `incident_schedule_rotation_beta` lands on a change already scheduled on that rotation, because the edit rewrites that scheduled change rather than who is on call now — easy to miss after importing a rotation. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/schedule_rotation_beta). (#445)
- Document `import` blocks on every resource page, alongside the existing `terraform import` command, so config-driven import can be reviewed and applied like any other change. (#446)

## v6.0.0

#### Breaking changes

- **Terraform 1.14 is now the minimum supported version.** Older CLIs may keep working, since the provider still advertises protocol 6, but we no longer test against or fix issues that only reproduce below 1.14. Pin to v5.x to stay on an older Terraform. (#435)

#### Other changes

- Add beta support for the v3 schedules API as the `incident_schedule_beta` and `incident_schedule_rotation_beta` resources and data sources, where a schedule and its rotations are separate resources so a rotation can be managed on its own — a new schedule has no rotations, and nobody is on call, until one is added. These are beta, so their schemas may change incompatibly; the existing v2 `incident_schedule` is unchanged and not deprecated. See the [docs](https://registry.terraform.io/providers/incident-io/incident/latest/docs/resources/schedule_beta). (#439)
- Fix adding an entry to an existing `incident_catalog_entries`, a node to an `incident_escalation_path`, or a template to an `incident_alert_source` failing the apply with `Provider produced inconsistent result after apply`, which the update to `terraform-plugin-framework` 1.19.0 would otherwise have introduced by planning nested `Computed` attributes as null rather than unknown. (#435)
- Internal: test against OpenTofu on every change, not just Terraform. (#435)

## v5.46.1

- Fix `Provider produced inconsistent result after apply` on `incident_workflow` when a workflow step gains new parameters, which failed the apply with `.steps[0].param_bindings: new element N has appeared`. Step `param_bindings` are positional, so when a step grows the API pads the bindings out to the new parameter count and creating a workflow returned more bindings than were configured. The provider now drops those trailing empty bindings. Bindings that carry data are kept, so a genuine change made outside Terraform still shows up as a diff.
- Return a diagnostic instead of panicking when the incident.io API client cannot be created, for example when `INCIDENT_ENDPOINT` is set to an invalid URL. Previously this crashed the provider with a raw Go stack trace; it now reports `Unable to Create incident.io API Client` with the underlying error, like every other failure in the provider.

## v5.46.0

- Add optional `permanent_member_user_ids` to `incident_schedule_sync_rule`, naming users who stay in the synced Slack user group regardless of who is on call. Omit the attribute to leave existing members unchanged on update; set it to `[]` to clear them.
- Stop `terraform apply` breaking when a user referenced by `email` or `slack_user_id` in the `incident_user` data source has been deactivated (e.g. offboarded). These lookups now include inactive users, so an already-scheduled user still resolves instead of failing the apply. The data source also exposes a computed `is_active` attribute and emits a plan-time warning (rather than an error) when it resolves an inactive user, nudging authors to move on-call responsibilities to an active user.
- Document import support for `incident_schedule_sync_target` and `incident_schedule_sync_rule`, the last two resources whose registry pages had no import example. Targets import by their ID; rules are nested under a schedule in the API, so they import by `schedule_id:rule_id`.
- Make importing either resource read it from the API up front, so the imported state is fully populated and an ID that doesn't exist fails with a clear message rather than silently importing an empty resource. An import ID with an empty schedule or rule ID is now rejected too, and an unexpected successful API response without a body returns a diagnostic instead of panicking.

## v5.45.0

- Add `group_alerts_summary` to the v3 `incident_alert_route` resource, on Slack and MS Teams channel targets under `message_config.destinations`. When enabled, grouped alerts render as a single editable group-summary message per channel instead of one message per alert.

## v5.44.2

- Fix `Provider produced inconsistent result after apply` on `incident_alert_route` when `escalation_config.when_alert_joins_group.mode` is `on_priority_increase` (or any mode other than `on_each_new_alert`) and `grace_period_seconds` is not set. The API echoes back a zero `grace_period_seconds` for these modes, but the field is only configurable with `on_each_new_alert` (it is rejected by validation and never sent otherwise), so the plan holds null. The provider now only reads `grace_period_seconds` into state when the mode is `on_each_new_alert`, matching how it is validated and sent.

## v5.44.1

- Fix `Provider produced inconsistent result after apply` on `incident_alert_route` when `escalation_config.escalation_targets` sets an escalation path. For escalation-path targets the API echoes the same binding back in `users` for legacy compatibility; the provider surfaced that duplicate, leaving the read-back set element (`users` non-null) unable to correlate with the planned element (`users = null`). The provider now keeps only `escalation_paths` for escalation-path targets.

## v5.44.0

- Add `owning_team_ids` to catalog type resource and data source

## v5.43.1

- Fix `Value Conversion Error` (`Path: path`) when importing an `incident_catalog_type_attribute` via an `import {}` block. When the API response for the catalog type did not contain the imported attribute, `buildModel` produced an untyped `path` list (`types.List[DynamicPseudoType]`) that the framework rejected while writing state. `buildModel` now always writes a fully-typed `path`, `ImportState` populates the full model (and returns a clear diagnostic if the catalog type or attribute can't be found), and `Read` removes the resource from state if the attribute no longer exists.

## v5.43.0

- Add `private_incident_scope` to workflow resource (`all` / `owning_teams` / `none`), deprecating `include_private_incidents`. The two may be set together as long as they agree (`include_private_incidents` is `true` for the `all` and `owning_teams` scopes, `false` for `none`)

## v5.42.0

- Add `owning_team_ids` to workflow resource

# v5.41.1

- Fix panic when importing or refreshing an `incident_escalation_path` if the API returns an unexpected successful response (e.g. a 2xx without the expected JSON body). The provider now returns a diagnostic with the response status instead of crashing on a nil pointer dereference.

## v5.41.0

This release adds support for a revised alert route configuration schema. Existing alert routes using the previous schema remain supported, though users are advised to migrate to the new schema, which better corresponds to the configuration options offered in incident.io.

#### Changes

The following changes are made to the `incident_alert_route` resource:

- Alert grouping configuration is moved out from `incident_config` to a new `grouping_config` object at the top level.
- The incident template is moved from `incident_template` to be nested under `incident_config`.
- Config for sending messages to Slack or Microsoft Teams is combined under `message_config`, instead of the separate `message_template` and `channel_config`.

Support for the previous configuration schema is retained, but using them will show deprectation warnings advising updating to the latest schema.

#### Migration

In simple cases, the easiest way to migrate will be to open each alert route in incident.io and re-export the Terraform configuration.

For other cases, here is a more detailed description of the changes you'll need to make -- you may wish to feed these into to your coding agent of choice:

- Setting the top-level `grouping_config` block is what selects the new schema — a route is on the new schema if and only if `grouping_config` is present. All of the changes below therefore have to be made together in a single edit; a half-migrated resource won't validate.
- Add a top-level `grouping_config` block and move the grouping settings out of `incident_config` into it:
  - `incident_config.grouping_keys` → `grouping_config.default.grouping_keys`.
  - `incident_config.grouping_window_seconds` → `grouping_config.default.window_seconds`.
  - Add `grouping_config.default.enabled = true` (new, required).
  - Add `grouping_config.default.window_type` (new, required when enabled): `"rolling"` extends the window each time a new alert joins the group; `"fixed"` holds the window from the first alert. `"rolling"` matches the previous grouping behaviour — if unsure, re-export the route from incident.io to see which value it uses.
  - If the route was not grouping before (no grouping fields set), still add `grouping_config` with `default = { enabled = false }`, and leave `grouping_keys`, `window_seconds`, and `window_type` unset — they are rejected when `enabled = false`.
- Translate `defer_time_seconds` and `auto_relate_grouped_alerts` into `escalation_config.when_alert_joins_group`. Both fields are removed from `incident_config`; the behaviour is now an escalation mode applied when a subsequent alert joins an existing group:
  - `auto_relate_grouped_alerts = true` → `when_alert_joins_group = { mode = "on_priority_increase" }` (later alerts join the existing incident and only re-escalate when they raise the priority).
  - `auto_relate_grouped_alerts = false` → `when_alert_joins_group = { mode = "on_each_new_alert" }` (every alert joining the group escalates).
  - `defer_time_seconds = N` → `when_alert_joins_group.grace_period_seconds = N`. This is only valid with `mode = "on_each_new_alert"` and cannot be combined with `on_priority_increase`. If you previously set a defer time alongside `auto_relate_grouped_alerts = true`, the grace period no longer applies — drop it.
  - `when_alert_joins_group` is only valid when `grouping_config.default.enabled = true`; omit it otherwise.
- Replace `channel_config` and the top-level `message_template` with a single `message_config` block:
  - Each `channel_config` element becomes an element of `message_config.destinations`.
  - The top-level `message_template` moves to `message_config.template`.
  - `message_config` is required on the new schema. If the route had neither, add `message_config = { destinations = [] }`.
- Move the top-level `incident_template` under `incident_config.template`:
  - Relocate the whole block; all fields keep the same shape.
  - Remove the `workspace` binding if present — it is not supported on the new schema. Use [incident channel workspaces](https://docs.incident.io/getting-started/slack-enterprise-grid#configuring-incident-channel-workspaces) to configure workspaces instead.
  - `incident_config.template` is only valid when `incident_config.enabled = true`. If incident creation is disabled, omit the template, leave `condition_groups` empty, and leave `auto_decline_enabled` unset.
  - Delete the now-empty top-level `incident_template` block.
- Remove every deprecated attribute once its replacement is in place. With `grouping_config` set, the provider rejects `channel_config`, `message_template`, `incident_template`, and `incident_config`'s `grouping_keys` / `grouping_window_seconds` / `defer_time_seconds` / `auto_relate_grouped_alerts`.

As with any Terraform changes, we strongly recommend running `terraform plan` and inspecting the changes it would make before applying your updated configuration.


## v5.40.0

- Add an optional `rotation_id` to `incident_schedule_sync_rule`, scoping a sync rule to a single rotation on the schedule. Omit it to sync all rotations (the previous behaviour); to feed a Slack user group from several rotations, create one rule per rotation pointing at the same target.
- Validate at plan time that `http_custom_options` is only set when `source_type = "http_custom"` (and is required for it). Previously these options were accepted but silently dropped by the API for other source types — including the legacy `http` source — which surfaced as a `Provider produced inconsistent result after apply` error.

## v5.39.0

- Fix `Provider produced inconsistent result after apply` and perpetual diffs on engine param-binding `literal` fields when JSON containing HTML characters (`>`, `<`, `&`) is supplied by an encoder that does not HTML-escape (e.g. CDKTF `JSON.stringify`, `file()`, heredocs). The `literal` field now uses a semantic-equality string type that treats byte-different-but-equivalent JSON as equal.
- Fix plan-time crash on `incident_escalation_path` when `path`, `targets`, or `working_hours` derive from unknown values (e.g. a `local` indexed by a variable, or another resource's computed attribute)
- Fix crash on `incident_escalation_path` when `if_else` nodes are nested at the maximum supported depth, and reject nesting beyond it at plan time with a clear error instead of an opaque API failure

## v5.38.1

- Mark `incident_schedule_sync_target` and `incident_schedule_sync_rule` resources as managed by Terraform

## v5.38.0

- Add `incident_schedule_sync_target` and `incident_schedule_sync_rule` resources for syncing schedules to Slack user groups

## v5.37.0

- Support new escalation path schedule modes (`currently_on_call_for_rota`, `next_on_call_for_rota`, `next_on_call`) and the associated `selected_rota_id` target field

## v5.36.0

- Add support for transform expressions on email alert source

## v5.35.2

- Support escalation path nesting up to a depth of 4

## v5.35.1

- Fix inconsistent state warning for `auto_resolve_incident_alerts`

## v5.35.0

- Add heartbeat monitoring options to alert source resource (`interval`, `grace_period_seconds`, `failure_threshold`)

## v5.34.0

- Add support for `delay` nodes on escalation paths

## v5.33.0

- Add `alert_events_url` to alert source resource and data source

## v5.32.0

- Add `incident_maintenance_window` resources to create maintenance windows

## v5.31.0

- Add support for `repeat_config` on escalation paths

## v5.30.0

- Add support for `emoji` on alert attributes

## v5.29.0

- Add auto_resolve_incident_alerts and auto_resolve_timeout_minutes to alert source provider

## v5.28.0

- Added support for `merge_strategy` on alert attributes


## v5.27.0

- Add support for `message_template` on alert routes

## v5.26.2

- Add plan-time validation to the `branches` operations in `expressions`

## v5.26.1

- Fix error when workflow steps are upgraded

## v5.26.0

- Fixes an issue where you couldn't destroy catalog entries where the type was managed and you were only managing a subset of its attributes
- Fixes an issue where `incident_template.severity` was being required, when it's actually optional

## v5.25.0

- Add support for `owning_team_ids` for alert sources and alert routes

## v5.24.1

- Fix `schema_only` drift when catalog type attribute mode changes

## v5.24.0

- Add support for private alert sources

## v5.23.1
- Fix handling of empty `external_id` in catalog entries

## v5.23.0
- Add "include_private_escalations" option to workflows

## v5.22.0

- Add "incident_escalation_path" data source for getting escalation paths by id or name

## v5.21.1

- Revert `expressions` to use a set type. There order isn't consistent when coming back from the server.

## v5.21.0

- Improve terraform plan performance by using a list type rather than set for `conditions`, `condition_groups` and `expressions`. This may cause a one-time ordering changes in plans, this is expected and will resolve after applying.

## v5.20.0

- Improve terraform plan performance by using a list type rather than set for `array_values`. This may cause a one-time ordering changes in plans, this is expected and will resolve after applying.
- Add support for `auto_relate_grouped_alerts` for Alert Routes

## v5.19.1

- Performance improvement: `incident_catalog_entries` now uses bulk update API to batch updates in groups of 100, significantly reducing API calls for large catalog syncs

## v5.19.0

- Automatically remove resources from Terraform state if they're not found remotely (contribution from @maxtacu)

## v5.18.0

- We will now allow you to use dynamic variables for `working_intervals` in `incident_schedule`.

## v5.17.1

- Handle 404s when an alert attribute has been deleted outside of Terraform (contribution from @maxtacu)

## v5.17.0

- Fix rate limiting by adding missing unit to backoff

## v5.16.0

- Add error logging for panics

## v5.15.0

- Add debug logging for outbound HTTP requests
- Fixed a bug where catalog type attributes weren't defaulting to being marked as managed via Terraform, unless explicitly marked. You may see a change in the state of schema_only in your next plan if you hadn't set it previously.

## v5.14.0

- Fix issue with HTML-like characters (e.g. `>`) in JSON engine values being incorrectly encoded
- Clarify that `source_repo_url` is required for catalog types in documentation
- Update dependencies to latest versions

## v5.13.0

- Support for custom HTTP alert source configuration
- Allow configuration of `ack_mode` for escalation paths
- Improve description for `use_name_as_identifier` field in catalog types to be clearer
- Improve escalation path resource description to be more focused

## v5.12.0

- Fix `incident_catalog_type` to be able to better handle undefined or empty category lists
- Expose `incident_catalog_entries` in the documentation
- No longer escape HTML characters in engine JSON strings
- `incident_alert_attribute` now has an optional `required` property. Set this
  to true for attributes which you expect to be present on all alerts.

## v5.11.0

- Add `incident_catalog_entries` data source to get catalog entries for a specific catalog type. This is useful for
  building up a list of catalog entries which you might be managing via catalog-importer.

## v5.10.0

- Enforce consistent ordering of keys in engine literal values which are JSON objects.
- Made `handovers` on `incident_schedule.config.rotations.*` required, as it
  was always required by the API, but was not marked as such in the provider.
- Switch `runs_on_incident_modes` on workflow resources to be a set and not a
  list, so it's not sensitive to ordering.
- Add `incident_schedule` data source for retrieving existing schedules by ID or name.

## v5.9.1

- Improve documentation to reflect potential values of enumerated values.
- Improve example for `incident_alert_route` documentation.

## v5.9.0

- Update the documentation for `incident_alert_source`, `incident_alert_route`, `incident_escalation_path` and `incident_schedule` to reference the 'Export' flow
  in the dashboard
- Adds `incident_alert_sources` as a plural data source, to retrieve a list of your
  alert sources

## v5.8.0

- `incident_schedule_resource` now uses sets for rotations as the ordering of them does not matter.
- Alert sources and alert routes created by Terraform or imported to Terraform will be tagged
  as such and won't be editable in the incident.io dashboard.

## v5.7.1

- Support up to 3 levels of branch nesting on escalation paths

## v5.7.0

- Improve the documentation for `team_ids` in `incident_escalation_path`
- `incident_alert_source` supports dynamic values for all attributes - for example initialising attributes from local variables.

## v5.6.0

- Improve the documentation for `channel_config` in `incident_alert_route`
- Fix a bug where empty slices of `team_ids` would be sent to the API as `null`
- Fix a bug where empty slices of `managed_attributes` would mean we mark every attribute as managed in Terraform, whereas it should mean every attribute is managed in the dashboard.

## v5.5.0

- Add `grouping_window_seconds` to alert route incident config. This is a required field
  that was being defaulted to 0, meaning any alert route created through terraform ended
  up with grouping disabled.
- Fix a bug where custom fields would show a diff when specified in a different order to
  when the custom field itself was created. As ordering does not matter, this now uses a
  set rather than a list.
- Make `incident_template` required on alert routes. This was previously marked optional,
  but our provider would crash if it was not supplied. This is also required by our API,
  so we have made it required in the provider.

Note that we've decided to release this as a minor version despite the breaking change of
`grouping_window_seconds` being required. This is because the field was previously
defaulted to 0, and so any alert route created through terraform would have had
grouping disabled. As such, we consider this a bug fix and encourage all users to upgrade.

If you want to leave grouping disabled, set `grouping_window_seconds` to 0.

## v5.4.2

- Add validation for RFC3339 timestamp format in `handover_start_at` and `effective_from` fields to prevent invalid dates
- `incident_alert_route` supports dynamic values for all attributes - for example enabling `channel_config` using a variable.
- Fixed a bug where the plan for `incident_alert_route` would always show a diff for `incident_template.name.array_value` and `incident_template.summary.array_value`.

## v5.4.1

- Allow `terraform import` for `incident_catalog_type_attribute`
- Add `terraform import` support to the documentation

## v5.4.0

- Adds `incident_alert_route` resource for managing alert routes.

## v5.3.2

- In the catalog entry resource, we now guard against cases where the type of
  `attribute_values` is inferred to be unknown during the validation of managed
  attributes.

## v5.3.1

When loading workflows, ensure that any additional parameter bindings are
skipped, so that `apply` does not see these as differences.

## v5.3.0

The `incident_schedule` and `incident_escalation_path` resources now support a
`team_ids` attribute to associate those resources with a team.

## v5.3.0-beta1

The `incident_schedule` and `incident_escalation_path` resources now support a
`team_ids` attribute to associate those resources with a team.

## v5.2.0

Temporarily remove `team_ids` support.

## v5.1.0

The `incident_schedule` and `incident_escalation_path` resources now support a
`team_ids` attribute to associate those resources with a team.

## v5.0.0

#### Breaking changes

`incident_catalog_type`'s `source_repo_url` attribute is now required.

This prevents the catalog type from being edited manually, and ensures
there is a link from the incident.io dashboard to the configuration that defines
the catalog type.

#### Schema-only attributes

Sometimes you want to define most of a catalog entry's attributes in Terraform,
but allow other attributes to be edited in the incident.io dashboard.

This is now possible with **schema-only attributes**:

- add `schema_only = true` to the `incident_catalog_type_attribute` resource to
  mark the attribute as schema-only: it will be created by Terraform, but values
  can be edited in the incident.io dashboard.
- add `managed_attributes` to the `incident_catalog_entry` or
  `incident_catalog_entries`, and specify only the attributes that should be
  managed in Terraform.

  By excluding schema-only attributes from this list, changes to those attribute
  values made in the dashboard will not cause unnecessary diffs when you next
  run `terraform plan`.

#### New data sources

There are now data sources for `incident_catalog_type_attribute` and `incident_catalog_entry`.

These allow you to look up an attribute by its catalog type ID and name, and an
entry by its catalog type ID and name, external ID, or alias.

This is useful for:

- managing entries of a catalog type across multiple modules: you can use the
  `incident_catalog_type_attribute` data source to get the ID of attributes,
  without needing to pass the ID between modules.
- using data from your catalog elsewhere in Terraform: for example attributes of
  your `Team` catalog type.

## v4.3.3

- Fixed a panic when using an `incident_escalation_path` with a `notify_channel`
  node that has a `time_to_ack_interval_condition` set.

## v4.3.2

- The order of attributes set within an alert source's `template` block is now
  ignored when planning and applying changes.

## v4.3.1

- Mark the 'email_address' and 'secret_token' fields on incident_alert_source as
  remaining the same for the lifetime of an alert source, to avoid misleading
  plans.

## v4.3.0

- `incident_custom_field` resource now supports catalog-powered custom fields,
  including controlling which attribute is used to group options, add helptext,
  and filter the available options by another field's value.
- `incident_custom_field` data source exposes extra attributes for
  catalog-powered custom fields.

## 4.2.0

- `incident_alert_attribute` resource and data source, for managing your alert attributes
- `incident_alert_source` resource for managing your alert sources
- A number of dependencies have been updated.

## 4.1.0

- Escalation paths created by Terraform or imported to Terraform will be tagged
  as such and won't be editable in the incident.io dashboard.

## 4.0.4

- Updates the documentation for custom fields

## 4.0.3

- Updates to documentation

## 4.0.2

- Adds support for adding slack_channel nodes to escalation paths

## 4.0.1

- Ensures that client operations will fail with errors when an endpoint would
  otherwise have returned 204 no content for a successful operation.

## 4.0.0

- Fixes an issue where the provider might fail to import Terraform state for a schedule with working hours applied

To upgrade to v4.0.0, if you've got on-call schedules with working hours specified in your Terraform code, you'll need to rename the following properties of your `working_intervals`:

- `day` -> `weekday`
- `start` -> `start_time`
- `end` -> `end_time`

## 3.8.11

- Add `external_id` to `resource_catalog_entry`

## 3.8.10

- Fix another issue with condition group arrays that was producing inconsistent apply results

## 3.8.9

- Fix a bug with the serialisation of empty condition group arrays that caused validation errors

## 3.8.8

- Support workflow shortforms for triggering manual workflows.
- Fix regression from 3.8.6 that impacted creating and updating schedules with working intervals

## 3.8.7

- Migrate to a new internal client, no functional changes.

## 3.8.6

- Add support for the `incident_incident_role` data source.

## 3.8.5

- Fixed an issue (#99) where the provider crashed if a round robin config with no minutes was provided

## 3.8.4

- Add support for `holidays_public_config` on the `incident_schedule` resource

## 3.8.3

- Retry on 429 responses from the API, respecting the Retry-After header

## 3.8.2

- Fixed incorrect `produced an unexpected new value` errors when configuring escalation paths

## 3.8.1

- Improved handling of HTTP errors

## 3.8.0

- Add support for `schedule_mode` on the `incident_escalation_path` resource target parameter
- Add support for `round_robin_config` on the `incident_escalation_path` resource level parameter

## 3.7.0

- Add support for path attributes on the `incident_catalog_type_attribute` resource
- Add support for categories on the `incident_catalog_type` resource

## 3.6.0

- `incident_escalation_path` for configuring escalation paths.

## 3.5.0

- data sources for `incident_custom_field` and `incident_custom_field_option`, contributed
  by @mdb

## 3.4.0

- data source for `incident_catalog_type` to allow for lookups of catalog types

## 3.3.1

- Docs update to include examples of `incident_workflow` resource

## 3.3.0

- Add support for workflows using the `incident_workflow` resource

## 3.2.3

- Docs update to include examples of `incident_schedule` resource

## 3.2.2

- Adds supports for on-call schedules using the `incident_schedule` resource
- Adds support for user looksups using the `incident_user` data source

## 3.2.1

- Add support for setting the source_repo_url on catalog types
- Fix a bug where we'd panic if we received a specific kind of error when updating catalog entries

## 3.2.0

- Add support for backlink attributes on catalog types

## 3.1.2

- Marks type_name as requiring a replace, as it is immutable
- Updates our docs so they are a lot clearer on how to connect attributes

## 3.1.1

- Handle 404 for all resources without panicking, and remove resource from state

## 3.1.0

- Add support for setting the `type_name` of a catalog type. This allows
  other catalog attributes to refer to this type by a friendly name, rather than
  the randomly generated ID

## 3.0.0

- Remove SemanticType from catalog types (This has never been used by our
  application, so we've decided to remove it from the provider as we have no
  plans to use it.)
- Move to CustomFieldsV2 API as we are deprecating a number of fields from the
  CustomFieldsV1 API (required, show_before_closure, show_before_creation,
  show_before_update, show_in_announcement_post). These will now be controlled
  via 'Incident Forms' which (for now) will only be available via the web
  dashboard. This will enable users to have much more control over the way they
  configure their incident forms.
- Move to IncidentRolesV2 API as we are deprecating the `required` field from the
  IncidentRolesV1 API. This will now be controlled via 'Incident Forms' which
  (for now) will only be available via the web dashboard. This will enable users
  to have much more control over the way they configure their incident forms.

To upgrade to v3, you will need to remove the deprecated fields from any `custom_field` and `incident_role` resources.
You'll also need to remove any references to `semantic_type`

## 2.0.2

- Handle omission of empty list or null array_value in catalog entries (#36)

## 2.0.1

- Update client to latest API schema
- Remove any disclaimers about the catalog being in beta ahead of launch

## 2.0.0

- Rename `alias` in catalog_entries and catalog_entry to `aliases` in support
  for multiple alias entries
- Handle catalog types having been removed without panicking

## 1.4.3

- Handle 404 for catalog types without panicking

## 1.4.2

- Fix bug in framework patch that meant we never defaulted our log level

## 1.4.1

- Pin the correct dependency to include our logging patch

## 1.4.0

- incident_catalog_entries for large entry counts

## 1.3.1

- Fix bug around omitted empty arrays

## 1.3.0

- Support alias and rank for catalog_entry

## 1.2.0

- Technically new feature, this represents attribute values on catalog entries
  as sets to avoid unnecessary diffs when reordering the attributes

## 1.1.0

- Adds support for catalog types, attributes and entries

## 1.0.3

- Bugfix for terraform provider variables

## 1.0.2

- Fix API key setting via provider attribute
- Provide user-agent of terraform-provider-incident/version for all requests
- Fix creating severities without providing a rank

## 1.0.1

- Severity rank is computed (https://github.com/incident-io/terraform-provider-incident/pull/2)

## 1.0.0

Initial release, including support for:

- Custom fields (`incident_custom_field`)
- Custom field options (`incident_custom_field_option`)
- Incident roles (`incident_incident_role`)
- Severities (`incident_severity`)
- Statuses (`incident_status`)
