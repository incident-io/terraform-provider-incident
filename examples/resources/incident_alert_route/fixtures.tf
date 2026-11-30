# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

resource "incident_alert_source" "http" {
  name        = "HTTP"
  source_type = "http"

  title = {
    literal = "{{payload.title}}"
  }

  description = {
    literal = "{{payload.description}}"
  }
}

resource "incident_custom_field" "type_field" {
  name        = "Type"
  description = "The type of incident"
  field_type  = "single_select"
}
