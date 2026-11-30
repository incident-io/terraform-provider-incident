# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

resource "incident_schedule" "platform" {
  name     = "Platform on-call"
  timezone = "Europe/London"
}

data "incident_user" "platform_manager" {
  email = "platform_manager@example.com"
}

resource "incident_schedule_sync_target" "platform_eu_oncall" {
  add_bot_to_group    = true
  slack_user_group_id = "S0123456789"
}

resource "incident_schedule_sync_target" "platform_next_oncall" {
  add_bot_to_group    = true
  slack_user_group_id = "S0123456789"
}

resource "incident_schedule_sync_target" "platform_team" {
  add_bot_to_group    = true
  slack_user_group_id = "S0123456789"
}
