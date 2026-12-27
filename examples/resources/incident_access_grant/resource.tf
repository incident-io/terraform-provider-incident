resource "incident_access_group" "responders" {
  name = "Incident responders"
}

# An access group's principal attribute names it as the principal of a grant. A grant on
# the organization gives privileges across the whole organization. It takes no resource
# id: the organization comes from your API key.
resource "incident_access_grant" "responders" {
  principal = incident_access_group.responders.principal
  resource = {
    type = "organization"
  }
  privileges = [
    "incidents.manage",
  ]
}

# A grant on one resource needs that resource's id. Use connector, not
# telemetry_data_source, for a telemetry data source that is a connector. A connector
# takes the privileges of a telemetry data source.
resource "incident_access_grant" "responders_grafana" {
  principal = incident_access_group.responders.principal
  resource = {
    type = "connector"
    id   = "01HXYZ0000000000000000GRAF"
  }
  privileges = [
    "telemetry.view",
  ]
}

# You can also manage what the admin and standard base groups can do. Destroying one of
# these organization grants leaves the group's privileges as they are.
data "incident_access_group" "standard" {
  slug = "standard"
}

resource "incident_access_grant" "standard" {
  principal = data.incident_access_group.standard.principal
  resource = {
    type = "organization"
  }
  privileges = [
    "incidents.manage",
    "schedule_overrides.manage",
  ]
}

# An agent principal holds access for an agent. To add to an agent's default access, look
# up its default agent principal by the ID shown in the dashboard.
data "incident_agent_principal" "workflows_default" {
  id = "01HXYZ0000000000000000AGNT"
}

resource "incident_access_grant" "workflows_default" {
  principal = data.incident_agent_principal.workflows_default.principal
  resource = {
    type = "organization"
  }
  privileges = [
    "code.view",
  ]
}
