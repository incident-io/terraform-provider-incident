# Replaces resource "incident_alert_route" "payments". One block covers every instance of a
# route declared with for_each or count.
removed {
  from = incident_alert_route.payments

  lifecycle {
    destroy = false
  }
}
