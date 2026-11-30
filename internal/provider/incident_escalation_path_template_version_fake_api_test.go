package provider

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These are TestEscalationPathAPIVersionFakeAPI for escalation path templates, which pick
// their API version the same way, against the same fake.

// escalationPathTemplateVersionConfig is escalationPathVersionConfig as a template: the
// same sequences, with the parameter a template has to declare.
func escalationPathTemplateVersionConfig(targetSetting, branchIf string) string {
	return fmt.Sprintf(`
resource "incident_escalation_path_template" "test" {
  name  = "Platform"
  start = "main"

  params = {
    schedule = { label = "Schedule", type = "CatalogEntry[\"Schedule\"]" }
  }

  sequences = {
    main = {
      nodes = [
        { level = { targets = [{ id = "01SCHEDULE", type = "schedule", %[1]s }], time_to_ack_seconds = 300 } },
        { branch = { if = { %[2]s }, then = "urgent" } },
      ]
    }
    urgent = {
      nodes = [
        { level = { targets = [{ id = "01SCHEDULE", type = "schedule", %[1]s }], time_to_ack_seconds = 300 } },
      ]
    }
  }
}
`, targetSetting, branchIf)
}

var (
	escalationPathTemplateV2Config = escalationPathTemplateVersionConfig(`urgency = "high"`, `priority_one_of = ["01P1"]`)
	escalationPathTemplateV3Config = escalationPathTemplateVersionConfig(`interruption_level = "high"`, `urgency_one_of = ["01HIGH"]`)
)

func TestEscalationPathTemplateAPIVersionFakeAPI(t *testing.T) {
	const address = "incident_escalation_path_template.test"
	firstTarget := `sequences.main.nodes.0.level.targets.0`

	t.Run("a V2 config stays on V2, and moves to V3 in place", func(t *testing.T) {
		fake := newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{
				{
					Config: escalationPathTemplateV2Config,
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, firstTarget+".urgency", "high"),
						resource.TestCheckNoResourceAttr(address, firstTarget+".interruption_level"),
						resource.TestCheckResourceAttr(address, "sequences.main.nodes.1.branch.if.priority_one_of.0", "01P1"),
						checkCalledOnly(fake, "v2", "POST /v2/escalation_path_templates"),
					),
				},
				{
					// The config change is the migration, applied as an update through V3. A
					// template's plan-time check needs it to exist, so it runs on the update.
					Config: escalationPathTemplateV3Config,
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr(address, firstTarget+".interruption_level", "high"),
						resource.TestCheckNoResourceAttr(address, firstTarget+".urgency"),
						resource.TestCheckResourceAttr(address, "sequences.main.nodes.1.branch.if.urgency_one_of.0", "01HIGH"),
						checkWroteOnly(fake, "v3", "PUT /v3/escalation_path_templates/{id}", "POST /v3/escalation_path_templates/actions/validate"),
					),
				},
			},
		})
	})

	t.Run("a config without V2 fields goes through V3", func(t *testing.T) {
		fake := newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{{
				Config: escalationPathTemplateV3Config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(address, firstTarget+".interruption_level", "high"),
					checkCalledOnly(fake, "v3", "POST /v3/escalation_path_templates"),
				),
			}},
		})
	})

	t.Run("an import reads through V3", func(t *testing.T) {
		fake := newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{
				{Config: escalationPathTemplateV2Config},
				{
					// The template was written with priority conditions, which V3 shows as
					// their default urgencies: a V2 config then plans a one-time update.
					//
					// No Config: the step reuses the last one, which the harness gave the
					// required_providers block that OpenTofu needs to find this provider.
					ResourceName:  address,
					ImportState:   true,
					ImportStateId: "01FAKEPATH0000000000000001",
					ImportStateCheck: func(states []*terraform.InstanceState) error {
						if len(states) != 1 {
							return fmt.Errorf("got %d states, want 1", len(states))
						}
						attrs := states[0].Attributes
						if got := attrs[firstTarget+".interruption_level"]; got != "high" {
							return fmt.Errorf("got interruption_level %q, want high", got)
						}
						if got := attrs["sequences.main.nodes.1.branch.if.urgency_one_of.0"]; got != "01HIGH" {
							return fmt.Errorf("got urgency_one_of %q, want 01HIGH", got)
						}
						for _, call := range fake.takeCalls() {
							if call == "GET /v3/escalation_path_templates/{id}" {
								return nil
							}
						}
						return fmt.Errorf("the import never read through V3")
					},
				},
			},
		})
	})

	t.Run("a V2 template saved with urgency conditions is read through V3", func(t *testing.T) {
		fake := newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{
				{Config: escalationPathTemplateV2Config},
				{
					// Someone saves the template in the dashboard, which writes urgency
					// conditions V2 can no longer show. The refresh still succeeds, and the
					// V2 config plans the change back.
					PreConfig: func() {
						fake.setConditionSubject("01FAKEPATH0000000000000001", escalationUrgencySubject, "01HIGH")
					},
					Config:             escalationPathTemplateV2Config,
					PlanOnly:           true,
					ExpectNonEmptyPlan: true,
				},
				{
					// V2 can't write it back, and the error says how to move to V3.
					Config:      escalationPathTemplateV2Config,
					ExpectError: regexp.MustCompile(`Escalation path template branches on urgency`),
				},
				{
					Config: escalationPathTemplateV3Config,
					Check:  resource.TestCheckResourceAttr(address, "sequences.main.nodes.1.branch.if.urgency_one_of.0", "01HIGH"),
				},
			},
		})
	})

	t.Run("a config mixing V2 and V3 fields is refused", func(t *testing.T) {
		newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{{
				Config:      escalationPathTemplateVersionConfig(`interruption_level = "high"`, `priority_one_of = ["01P1"]`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Escalation path template mixes deprecated and current attributes`),
			}},
		})
	})

	t.Run("the data source reads a template branching on urgency", func(t *testing.T) {
		newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{
				{Config: escalationPathTemplateV3Config},
				{
					Config: escalationPathTemplateV3Config + `
data "incident_escalation_path_template" "test" {
  id = incident_escalation_path_template.test.id
}
`,
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", firstTarget+".interruption_level", "high"),
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", firstTarget+".urgency", "high"),
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", "sequences.main.nodes.1.branch.if.urgency_one_of.0", "01HIGH"),
					),
				},
			},
		})
	})

	t.Run("the data source reads a template branching on priority as before", func(t *testing.T) {
		newFakeVersionedEscalationPathTemplatesAPI(t)

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
			Steps: []resource.TestStep{
				{Config: escalationPathTemplateV2Config},
				{
					Config: escalationPathTemplateV2Config + `
data "incident_escalation_path_template" "test" {
  id = incident_escalation_path_template.test.id
}
`,
					Check: resource.ComposeTestCheckFunc(
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", firstTarget+".urgency", "high"),
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", firstTarget+".interruption_level", "high"),
						resource.TestCheckResourceAttr("data.incident_escalation_path_template.test", "sequences.main.nodes.1.branch.if.priority_one_of.0", "01P1"),
					),
				},
			},
		})
	})
}
