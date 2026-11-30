# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

data "incident_catalog_entry" "platform_team" {
  catalog_type_id = "01FCNDV6P870EA6S7TK1DSYDG0"
  identifier      = "platform"
}

data "incident_catalog_entry" "security_team" {
  catalog_type_id = "01FCNDV6P870EA6S7TK1DSYDG0"
  identifier      = "security"
}
