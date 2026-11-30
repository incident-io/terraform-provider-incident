################################################################################
# Simple Example
################################################################################
resource "incident_catalog_type" "simple_example" {
  name            = "Simple Example"
  description     = "A simple example catalog type"
  source_repo_url = "https://example.com/myrepo"
}

resource "incident_catalog_type_attribute" "example_url" {
  catalog_type_id = incident_catalog_type.simple_example.id
  name            = "url"
  type            = "String"
}

resource "incident_catalog_entries" "simple_example" {
  id = incident_catalog_type.simple_example.id

  entries = {
    foo = {
      name = "Foo"
      attribute_values = {
        # Map keys must be attribute ID (with parentheses for dynamic key), not attribute name
        (incident_catalog_type_attribute.example_url.id) = {
          value = "https://example.com/foo"
        }
      }
    }
    bar = {
      name = "Bar"
      attribute_values = {
        (incident_catalog_type_attribute.example_url.id) = {
          value = "https://example.com/bar"
        }
      }
    }
  }
}

################################################################################
# Complex Example with JSON Data Source
################################################################################
#
# Load a catalog from a JSON file. You may also use an HTTP endpoint or some
# other data source, or prepare this file using a script before terraform runs.
#
# We'll use an example taken from Backstage:
# https://backstage.io/docs/features/software-catalog/descriptor-format
#
/*
{
  "apiVersion": "backstage.io/v1alpha1",
  "kind": "Component",
  "metadata": {
    "annotations": {
      "backstage.io/managed-by-location": "file:/tmp/catalog-info.yaml",
      "example.com/service-discovery": "artistweb",
      "circleci.com/project-slug": "github/example-org/artist-website"
    },
    "description": "The place to be, for great artists",
    "etag": "ZjU2MWRkZWUtMmMxZS00YTZiLWFmMWMtOTE1NGNiZDdlYzNk",
    "labels": {
      "example.com/custom": "custom_label_value"
    },
    "links": [
      {
        "url": "https://admin.example-org.com",
        "title": "Admin Dashboard",
        "icon": "dashboard",
        "type": "admin-dashboard"
      }
    ],
    "tags": [
      "java"
    ],
    "name": "artist-web",
    "uid": "2152f463-549d-4d8d-a94d-ce2b7676c6e2"
  },
  "spec": {
    "lifecycle": "production",
    "owner": "artist-relations-team",
    "type": "website",
    "system": "public-websites"
  }
}
*/
locals {
  catalog = {
    for entry in jsondecode(file("catalog.json")) : entry["metadata"]["uid"] => entry
  }
}

################################################################################
# Create the type
################################################################################

# Define the catalog type, creating attributes that map to the values in the
# catalog data source.
resource "incident_catalog_type" "service" {
  name        = "Service"
  description = "All services that we run at Example Org"
  # Required. Point this at the repo that manages the type to send people there
  # instead of letting them edit it in the dashboard; "" keeps it editable.
  source_repo_url = ""
}

resource "incident_catalog_type_attribute" "service_owner" {
  catalog_type_id = incident_catalog_type.service.id

  name = "Owner"
  type = "String"
}

resource "incident_catalog_type_attribute" "service_description" {
  catalog_type_id = incident_catalog_type.service.id

  name = "Description"
  type = "String"
}

resource "incident_catalog_type_attribute" "service_tags" {
  catalog_type_id = incident_catalog_type.service.id

  name  = "Tags"
  type  = "String"
  array = true
}

################################################################################
# Provision the entries
################################################################################

# This is where we create all the entries. If we have any entries in Service
# that are not defined in this resource, we will delete them.
resource "incident_catalog_entries" "services" {
  id = incident_catalog_type.service.id

  entries = {
    # Map from the catalog external ID => entry value.
    for external_id, entry in local.catalog :

    # e.g. 2152f463-549d-4d8d-a94d-ce2b7676c6e2
    external_id => {
      # e.g. artist-web
      name = entry["metadata"]["name"],

      # We want to use the name as a potential reference value for this entry
      # from other entries.
      aliases = [entry["metadata"]["name"]],

      # Now build all attribute values for this entry, with an object
      # comprehension that filters out any attributes that we are missing values
      # for.
      attribute_values = {
        for attribute, binding in {
          # Owner (e.g. artist-relations-team)
          (incident_catalog_type_attribute.service_owner.id) = {
            value = try(entry["spec"]["owner"], null)
          },

          # Description (e.g. The place to be, for great artists)
          (incident_catalog_type_attribute.service_description.id) = {
            value = try(entry["metadata"]["description"], null)
          },

          # Tags (e.g. ["java"])
          (incident_catalog_type_attribute.service_tags.id) = {
            array_value = try(entry["metadata"]["tags"], null)
          },
        } : attribute => binding if try(binding.value, binding.array_value) != null
      }
    }
  }
}
