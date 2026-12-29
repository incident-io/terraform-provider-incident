# Look up an agent principal by ID, such as one made in the dashboard.
data "incident_agent_principal" "deploys" {
  id = "01G0J1EXE7AXZ2C93K61WBPYEH"
}

# Let workflows that use it read code.
resource "incident_access_grant" "deploys_code" {
  principal  = data.incident_agent_principal.deploys.principal
  resource   = { type = "organization" }
  privileges = ["code.view"]
}
