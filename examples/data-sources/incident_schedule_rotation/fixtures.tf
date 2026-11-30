# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

resource "incident_schedule" "platform" {
  name     = "Platform on-call"
  timezone = "Europe/London"
}
