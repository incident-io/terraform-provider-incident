# An agent principal for deploy workflows. Their agent steps hold its access on top of the
# Workflows agent's default access.
resource "incident_agent_principal" "deploys" {
  name = "Deploy workflows"
  kind = "workflows"
}

# Give it access with an access grant.
resource "incident_access_grant" "deploys_code" {
  principal  = incident_agent_principal.deploys.principal
  resource   = { type = "organization" }
  privileges = ["code.view"]
}
