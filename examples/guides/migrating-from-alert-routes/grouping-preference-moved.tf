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
