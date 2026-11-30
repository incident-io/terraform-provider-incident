# Look up escalation urgency IDs, for an escalation path branch's urgency_one_of.
# Escalation urgencies are entries of the EscalationUrgency catalog type.
data "incident_catalog_type" "escalation_urgency" {
  type_name = "EscalationUrgency"
}

# Find an entry by its name, external ID or an alias.
data "incident_catalog_entry" "urgent" {
  catalog_type_id = data.incident_catalog_type.escalation_urgency.id
  identifier      = "Urgent"
}

data "incident_catalog_entry" "critical" {
  catalog_type_id = data.incident_catalog_type.escalation_urgency.id
  identifier      = "Critical"
}

# An escalation urgency's ID is its catalog entry's external_id, not the entry's id.
resource "incident_escalation_path" "urgent_support" {
  name  = "Urgent support"
  start = "main"

  sequences = {
    main = {
      nodes = [
        {
          branch = {
            if = {
              urgency_one_of = [
                data.incident_catalog_entry.urgent.external_id,
                data.incident_catalog_entry.critical.external_id,
              ]
            }
            then = "page"
            else = "notify"
          }
        }
      ]
    }

    page = {
      nodes = [
        {
          level = {
            targets = [{
              type               = "user"
              id                 = data.incident_user.on_call.id
              interruption_level = "high"
            }]
            time_to_ack_seconds = 300
          }
        }
      ]
    }

    notify = {
      nodes = [
        {
          level = {
            targets = [{
              type               = "user"
              id                 = data.incident_user.on_call.id
              interruption_level = "low"
            }]
            time_to_ack_seconds = 300
          }
        }
      ]
    }
  }
}

data "incident_user" "on_call" {
  email = "on-call@example.com"
}
