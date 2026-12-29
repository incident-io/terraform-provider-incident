#!/bin/bash

# Import an agent principal made through the API using its ID. One made in the dashboard
# can't be imported: look it up with the incident_agent_principal data source instead.
terraform import incident_agent_principal.example 01ABC123DEF456GHI789JKL
