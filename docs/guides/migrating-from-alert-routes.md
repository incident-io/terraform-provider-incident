---
page_title: "Migrating from alert routes to alert rules"
subcategory: ""
description: |-
  How to move a configuration that manages alert routes or team grouping
  preferences onto alert rules, without recreating or destroying anything.
---

# Migrating from alert routes to alert rules

Alert rules replace alert routes. incident.io converts your organisation's
routes to rules when you switch, so the rules already exist by the time
Terraform sees them: this guide brings them into your configuration with
`import` blocks, moves your team grouping preferences across with `moved`
blocks, and takes your routes out of Terraform with `removed` blocks.

Switch first and update Terraform afterwards. Switching is done in the
dashboard, and is covered by
[Migrating from alert routes](https://docs.incident.io/on-call/alert-rules/migrating-from-alert-routes)
in the help centre. If you manage neither `incident_alert_route` nor
`incident_team_grouping_preference`, there is nothing to change in Terraform.

Once your organisation is on alert rules, Terraform can't create, change or
remove alert routes. Applies that don't touch a route keep working, but one that
changes a route fails until the routes are out of your configuration.

There is no state move from `incident_alert_route` to `incident_alert_rules`.
A route doesn't become one set of rules: several routes can end up in one team's
rules, or in your default rules. Your rules are imported from an export instead,
and your routes leave Terraform without being destroyed.

## Steps

### 1. Upgrade to 7.16.0 or later

`incident_alert_rules` and `incident_alert_grouping_preference` are in 7.12.0
and later, but the export can set `is_private` on an escalate action or
`enabled` on a block, which need 7.16.0. Coming from an earlier major version, follow
[Migrating to v7](https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-to-v7)
first, and apply the upgrade before you go on.

Do this before you switch if you can. An upgrade's plan may update your routes,
and that update only applies before the switch.

### 2. Switch to alert rules

Switch your organisation to alert rules in the dashboard.

### 3. Export your rules and grouping

Straight after you switch, the **Rules** page under **On-call → Alert routing**
offers **Update your Terraform for Alert Rules**. Select **Export to Terraform**
there, then copy the file or select **Download alert-rules.tf**.

The file holds every set of alert rules that Terraform doesn't already manage,
and the grouping preferences made when your routes were converted, each with an
`import` block. Teams are looked up with `incident_catalog_entry` data sources;
escalation paths and alert sources are written as IDs. Select **Include other
resources created for Alert Rules** first to manage the incident templates made
from your routes' inline templates too. Templates only come with rules that
aren't managed yet, so make that choice on your first export.

What the file leaves out, it names in a comment:

- Anything already managed in Terraform, such as a team's
  `incident_team_grouping_preference`, which step 5 moves across.
- A grouping preference that wasn't made by the conversion. It stays managed in
  the dashboard; to manage it in Terraform, export it from the grouping
  preferences page.
- A grouping preference with no default, because the resource would add one.
- A set of rules that uses agent triage actions, which can't be managed in
  Terraform yet.
- An incident template that sets no incident name, which the resource
  requires. The rules read it with an `incident_incident_template` data source
  instead.

Later on, **Export to Terraform** on the rules and grouping preferences pages
exports every set of rules or every grouping preference, without the incident
templates.

### 4. Add the export as it is

Add the exported file to your configuration unchanged, `import` blocks included.
They bring rules and grouping that already exist into Terraform without changing
them. Keep every block: anything that exists has to be imported, and a plan that
would create it instead fails, saying it already exists. If a comment in the file
says a line needs a later provider than yours, do as it says.

### 5. Move each team grouping preference

`incident_alert_grouping_preference` replaces `incident_team_grouping_preference`
and takes its state with a `moved` block, so the preference is neither destroyed
nor recreated. For each one:

1. Change the resource type to `incident_alert_grouping_preference`, and keep
   its local name.
2. Add `kind = "team"`. `team_id` and `default` stay as they were.
3. Add a `moved` block from the old address to the new one, and update any
   references to the old address.

```terraform
data "incident_catalog_type" "team" {
  name = "Team"
}

data "incident_catalog_entry" "payments" {
  catalog_type_id = data.incident_catalog_type.team.id
  identifier      = "Payments"
}

# Was incident_team_grouping_preference.payments. Keep its team_id and default as they were,
# and add kind.
resource "incident_alert_grouping_preference" "payments" {
  kind    = "team"
  team_id = data.incident_catalog_entry.payments.id

  default = {
    settings = {
      enabled        = true
      window_type    = "rolling"
      window_seconds = 1800
      grouping_keys  = [{ reference = "alert.title" }]
    }
  }
}

moved {
  from = incident_team_grouping_preference.payments
  to   = incident_alert_grouping_preference.payments
}
```

The new resource also manages the preference's branches and named expressions,
which the old one left to the dashboard. If the team has any, the plan shows
the moved preference losing them: declare them before you apply.

### 6. Replace each alert route with a `removed` block

Delete each `incident_alert_route` resource and put a `removed` block in its
place, with `destroy = false`, so Terraform forgets the route without trying to
delete it. Remove anything else that refers to a route, such as an output that
reads its ID.

```terraform
# Replaces resource "incident_alert_route" "payments". One block covers every instance of a
# route declared with for_each or count.
removed {
  from = incident_alert_route.payments

  lifecycle {
    destroy = false
  }
}
```

For a route declared in a module, use its address in the module, such as
`from = module.alerting.incident_alert_route.payments`.

### 7. Delete old `import` blocks

Delete any `import` block you already have whose `to` is an
`incident_alert_route` or an `incident_team_grouping_preference`. Its target no
longer exists in your configuration, so the plan fails until it is gone.

### 8. Plan, apply, then delete the blocks

Run `terraform plan`. It should show only the imports, the moves, and each route
as no longer managed, with `0 to destroy`. Terraform warns that some objects
will no longer be managed, which is expected. Adjust your configuration until the
plan looks like that, then apply it. A second plan should show no changes.

-> **Apply once the plan is right, and change nothing else in the same apply.**
Planning an import marks the imported rules and grouping as managed by Terraform
straight away, which locks them in the dashboard before anything is applied. Go
on to apply rather than stopping at a plan, and keep this change to the move to
alert rules alone, so nothing else holds up the apply. To plan without marking
anything, set `mark_imported_resources_as_managed = false` in the provider block;
an imported resource is then marked by the first apply that changes it.

Once every workspace using this configuration has applied, delete the `import`,
`moved` and `removed` blocks.

`removed` blocks need Terraform 1.7 or later, and a `moved` block between
resource types needs 1.8 or later. The provider has required Terraform 1.14 or
later since v6.0, so a supported setup has both.

~> **Read the plan before you apply it.** Nothing in this migration destroys
anything. A plan that destroys a route, a set of rules or a grouping preference
has misunderstood something: stop and find out why rather than applying it.

## Editing imported rules in the dashboard

Imported rules and grouping preferences are locked in the dashboard. To let
people edit one there and keep it in Terraform, set `unlock_in_dashboard = true`
on it, with `lifecycle { ignore_changes = [...] }` naming what they edit, or the
next apply reverts their edits.

To stop managing one in Terraform, replace it with a `removed` block with
`destroy = false`. Don't destroy your required or default rules to hand them
back: destroying them empties them.

## Doing it with an agent

The steps are mechanical once you have the export, so they can be handed to a
coding agent along with your configuration. Something like:

```text
Move this Terraform configuration from incident.io alert routes to alert rules,
following https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-from-alert-routes

- Add alert-rules.tf, the export from the dashboard, as it is.
- Replace each incident_team_grouping_preference with an
  incident_alert_grouping_preference of the same name, with kind = "team" and
  a moved block from the old address.
- Replace each incident_alert_route with a removed block whose lifecycle sets
  destroy = false, and remove anything that refers to a route.
- Delete any import block that targets an incident_alert_route or an
  incident_team_grouping_preference.
- Change nothing else in the same change.
- Run terraform plan until it shows only imports, moves and routes no longer
  managed, with nothing to destroy. Do not run terraform apply.
```

Read the diff and the plan yourself before applying: a plan proposing a create
where you expected an import, or any destroy at all, is the thing to catch.

## Troubleshooting

**The plan wants to destroy an alert route.** The route was deleted from the
configuration without a `removed` block, or its `removed` block doesn't set
`destroy = false`. Add one, and the plan shows the route as no longer managed.

**`Alert rules already exist` or `Grouping preference already exists`.** The plan
is creating something that exists instead of importing it: its `import` block
was removed, its `to` address doesn't match the resource, or the export is out
of date. Export again and compare.

**`Moved object still exists` or `Configuration for import target does not exist`.**
An `import` block still targets an `incident_team_grouping_preference` or an
`incident_alert_route`. Delete it, as step 7 describes.

**`Duplicate resource configuration` or `Duplicate data "..." configuration`.**
The export names its resources and data sources after what they describe, which
can match a name your configuration already uses. Rename the exported one, and
the `to` of its `import` block with it.

**A plan that fails reading alert rules, before you have switched.** Expected:
Terraform can't read your alert rules until you switch. Switch, then plan.
