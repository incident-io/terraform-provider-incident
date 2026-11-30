# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

resource "incident_alert_source" "prometheus" {
  name        = "Prometheus"
  source_type = "http"

  title = {
    literal = "{{payload.title}}"
  }

  description = {
    literal = "{{payload.description}}"
  }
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

resource "incident_alert_attribute" "service_name" {
  name  = "Service name"
  type  = "String"
  array = false
}

resource "incident_alert_attribute" "severity" {
  name  = "Severity"
  type  = "String"
  array = false
}

resource "incident_alert_attribute" "team" {
  name  = "Team"
  type  = "CatalogEntry[\"Team\"]"
  array = false
}

resource "incident_catalog_type" "service" {
  name            = "Service"
  description     = "Services we run"
  source_repo_url = "https://github.com/example/catalog"
}

resource "incident_catalog_type_attribute" "service_owner" {
  catalog_type_id = incident_catalog_type.service.id
  name            = "Owner"
  type            = "CatalogEntry[\"Team\"]"
}

resource "incident_catalog_entry" "platform_team" {
  catalog_type_id  = "01FCNDV6P870EA6S7TK1DSYDG0"
  name             = "Platform"
  attribute_values = []
}
