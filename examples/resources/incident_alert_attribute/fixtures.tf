# Declares what the examples in this directory refer to but leave out, so
# scripts/validate-examples.sh can validate them. The docs don't include it.

resource "incident_alert_source" "gcp_staging" {
  name        = "GCP staging"
  source_type = "cloud_monitoring"

  title = {
    literal = "{{payload.title}}"
  }

  description = {
    literal = "{{payload.description}}"
  }
}

resource "incident_alert_source" "gcp_production" {
  name        = "GCP production"
  source_type = "cloud_monitoring"

  title = {
    literal = "{{payload.title}}"
  }

  description = {
    literal = "{{payload.description}}"
  }
}

resource "incident_alert_source" "gcp_other" {
  name        = "GCP other workspace"
  source_type = "cloud_monitoring"

  title = {
    literal = "{{payload.title}}"
  }

  description = {
    literal = "{{payload.description}}"
  }
}
