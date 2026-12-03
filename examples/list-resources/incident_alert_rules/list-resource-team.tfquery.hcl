# List one team's rules.
list "incident_alert_rules" "payments" {
  provider = incident

  config {
    kind    = "team"
    team_id = "01ABC123DEF456GHI789JKL"
  }
}
