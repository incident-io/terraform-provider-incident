# Give the investigations agent read access to one telemetry data source, on top of its
# access across the organization. The organization grant must list the agent's locked
# privileges: the API refuses a save that leaves one out.
resource "incident_agent_access" "investigations" {
  kind = "investigations"

  grants = [
    {
      resource   = { type = "organization" }
      privileges = ["incidents.view", "custom_fields.view", "catalog.view", "chatbots.use", "documents.view"]
    },
    {
      resource   = { type = "telemetry_data_source", id = "01FCNDV6P870EA6S7TK1DSYDG0" }
      privileges = ["telemetry.view"]
    },
  ]
}
