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

### 1. Upgrade to 7.12.0 or later

`incident_alert_rules` and `incident_alert_grouping_preference` are in 7.12.0
and later. Coming from an earlier major version, follow
[Migrating to v7](https://registry.terraform.io/providers/incident-io/incident/latest/docs/guides/migrating-to-v7)
first, and apply the upgrade before you go on.

Do this before you switch if you can. An upgrade's plan may update your routes,
and that update only applies before the switch.

### 2. Switch to alert rules

Preview your converted rules in the dashboard, then switch. If your organisation
reaches its migration date first, it is switched for you.

### 3. Export your rules and grouping

Under **On-call → Alert routing → Rules**, export to Terraform. The export holds
every set of rules and every grouping preference that Terraform doesn't already
manage, each with an `import` block. Select **Include other resources created
for alert rules** first to manage those too, such as the incident templates made
from your routes' inline templates. Grouping preferences you already manage appear as a
comment, because step 5 moves those across.

### 4. Add the export as it is

Add the exported file to your configuration unchanged, `import` blocks included.
They bring rules and grouping that already exist into Terraform without changing
them. Your required and default rules always exist, so they are imported, never
created.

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

### 7. Plan, apply, then delete the blocks

Run `terraform plan`. It should show only the imports, the moves, and each route
as no longer managed, with `0 to destroy`. Terraform warns that some objects
will no longer be managed, which is expected. Adjust your configuration until the
plan looks like that, then apply it. A second plan should show no changes.

Once every workspace using this configuration has applied, delete the `import`,
`moved` and `removed` blocks.

`removed` blocks need Terraform 1.7 or later, and a `moved` block between
resource types needs 1.8 or later. The provider has required Terraform 1.14 or
later since v6.0, so a supported setup has both.

~> **Read the plan before you apply it.** Nothing in this migration destroys
anything. A plan that destroys a route, a set of rules or a grouping preference
has misunderstood something: stop and find out why rather than applying it.

## Getting the change ready before you switch

You can build the change before you switch, so it is ready to merge as soon as
you have. The preview in the dashboard has the same export: build your change
from it, and check it with `terraform validate`. Don't plan or apply it until
you have switched, because Terraform can't read your alert rules until then.

The export matches your alert routes when you took it. If anyone changes an
alert route before you switch, export again.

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
- Run terraform plan until it shows only imports, moves and routes no longer
  managed, with nothing to destroy. Do not run terraform apply.
```

Read the diff and the plan yourself before applying: a plan proposing a create
where you expected an import, or any destroy at all, is the thing to catch.

## Troubleshooting

**The plan wants to destroy an alert route.** The route was deleted from the
configuration without a `removed` block, or its `removed` block doesn't set
`destroy = false`. Add one, and the plan shows the route as no longer managed.

**The plan wants to create alert rules or a grouping preference instead of
importing them.** The `import` block's `to` address doesn't match the resource,
or the export is out of date. Export again and compare.

**`Duplicate resource configuration` or `Duplicate data "..." configuration`.**
The export names its resources and data sources after what they describe, which
can match a name your configuration already uses. Rename the exported one, and
the `to` of its `import` block with it.

**A plan that fails reading alert rules, before you have switched.** Expected:
Terraform can't read your alert rules until you switch. Switch, then plan.
