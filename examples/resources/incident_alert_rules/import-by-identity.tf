# Import a set of alert rules by its identity, on Terraform 1.12 or later. Replace the ID
# with a real ID from your incident.io organization.
import {
  to       = incident_alert_rules.example
  identity = { id = "01ABC123DEF456GHI789JKL" }
}
