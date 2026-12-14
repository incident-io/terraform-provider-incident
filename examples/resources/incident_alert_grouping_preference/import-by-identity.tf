# Import a grouping preference by its identity, on Terraform 1.12 or later. Replace the ID
# with a real ID from your incident.io organisation.
import {
  to       = incident_alert_grouping_preference.example
  identity = { id = "01ABC123DEF456GHI789JKL" }
}
