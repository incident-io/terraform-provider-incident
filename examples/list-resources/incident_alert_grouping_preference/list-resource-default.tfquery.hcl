# List only the organisation default.
list "incident_alert_grouping_preference" "default" {
  provider = incident

  config {
    kind = "default"
  }
}
