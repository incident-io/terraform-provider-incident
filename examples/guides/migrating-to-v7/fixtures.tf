# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

data "incident_catalog_entry" "platform_team" {
  catalog_type_id = "01FCNDV6P870EA6S7TK1DSYDG0"
  identifier      = "platform"
}

data "incident_user" "on_call" {
  email = "on_call@example.com"
}

data "incident_rich_text" "prometheus_alert" {
  feature_set = "rich"
  markdown    = "Alert from Prometheus"
}

data "incident_user" "alice" {
  email = "alice@example.com"
}

data "incident_user" "bob" {
  email = "bob@example.com"
}

resource "incident_alert_attribute" "environment" {
  name  = "Environment"
  type  = "String"
  array = false
}

resource "incident_alert_attribute" "regions" {
  name  = "Regions"
  type  = "String"
  array = true
}
