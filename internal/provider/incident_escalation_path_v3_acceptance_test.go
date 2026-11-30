package provider

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// These cover an escalation path choosing between the V2 and V3 APIs against the real
// API. TestAccEscalationPath covers a V2 config. What they leave to the fake API in
// incident_escalation_path_version_fake_api_test.go is branching on urgency, since the
// test account's escalation urgency ids aren't something a config can look up.

// testAccEscalationPathConfigV3 is testAccEscalationPathConfig moved to V3: the same
// path, with each target's urgency renamed to interruption_level. It branches on working
// hours, which both versions test the same way.
func testAccEscalationPathConfigV3() string {
	return strings.ReplaceAll(testAccEscalationPathConfig(), `urgency = "`, `interruption_level = "`)
}

// TestAccEscalationPathV3 creates a path through V3, reads it back unchanged, and imports it.
func TestAccEscalationPathV3(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEscalationPathConfigV3(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_escalation_path.test", "sequences.in_hours.nodes.0.level.targets.0.interruption_level", "high"),
					resource.TestCheckNoResourceAttr("incident_escalation_path.test", "sequences.in_hours.nodes.0.level.targets.0.urgency"),
					resource.TestCheckResourceAttr("incident_escalation_path.test", "sequences.out_of_hours.nodes.0.level.targets.0.interruption_level", "low"),
				),
			},
			{
				ResourceName:            "incident_escalation_path.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"start", "sequences"},
			},
		},
	})
}

// TestAccEscalationPathMigrateToV3 moves a path written through V2 to V3, which is a
// config change applied as an update in place.
func TestAccEscalationPathMigrateToV3(t *testing.T) {
	pathID := statecheck.CompareValue(compare.ValuesSame())

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEscalationPathConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					pathID.AddStateValue("incident_escalation_path.test", tfjsonpath.New("id")),
				},
			},
			{
				Config: testAccEscalationPathConfigV3(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("incident_escalation_path.test", plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					pathID.AddStateValue("incident_escalation_path.test", tfjsonpath.New("id")),
				},
				Check: resource.TestCheckResourceAttr("incident_escalation_path.test", "sequences.in_hours.nodes.0.level.targets.0.interruption_level", "high"),
			},
		},
	})
}

// v7ProviderVersion is the last release before escalation paths could use V3.
const v7ProviderVersion = "7.13.0"

// TestAccUpgradeEscalationPathV2Config checks that a V2 config applied by the last release
// plans no change on this one. Every target had to set urgency before, so every existing
// path is a V2 path.
func TestAccUpgradeEscalationPathV2Config(t *testing.T) {
	useReleasedProviderNamespace(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"incident": {
						Source:            "incident-io/incident",
						VersionConstraint: "= " + v7ProviderVersion,
					},
				},
				Config: releasedProviderRequirement() + testAccEscalationPathConfig(),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   releasedProviderRequirement() + testAccEscalationPathConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// The tests below are the ones above for escalation path templates, which choose their API
// version the same way. testAccEscalationPathTemplateConfig also builds a templated path
// from the template, which has no targets of its own and so always goes through V3.

// testAccEscalationPathTemplateConfigV3 is testAccEscalationPathTemplateConfig moved to V3,
// with the target's urgency renamed to interruption_level.
func testAccEscalationPathTemplateConfigV3() string {
	return strings.ReplaceAll(testAccEscalationPathTemplateConfig(), `urgency = "high"`, `interruption_level = "high"`)
}

// TestAccEscalationPathTemplateV3 creates a template through V3, reads it back unchanged,
// and imports it.
func TestAccEscalationPathTemplateV3(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEscalationPathTemplateConfigV3(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("incident_escalation_path_template.test", "sequences.main.nodes.0.level.targets.0.interruption_level", "high"),
					resource.TestCheckNoResourceAttr("incident_escalation_path_template.test", "sequences.main.nodes.0.level.targets.0.urgency"),
					resource.TestCheckResourceAttr("incident_escalation_path_template.test", "sequences.main.nodes.0.level.targets.0.binding.value_reference", "primary_schedule"),
				),
			},
			{
				ResourceName:            "incident_escalation_path_template.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"start", "sequences"},
			},
		},
	})
}

// TestAccEscalationPathTemplateMigrateToV3 moves a template written through V2 to V3, which
// is a config change applied as an update in place.
func TestAccEscalationPathTemplateMigrateToV3(t *testing.T) {
	templateID := statecheck.CompareValue(compare.ValuesSame())

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccEscalationPathTemplateConfig(),
				ConfigStateChecks: []statecheck.StateCheck{
					templateID.AddStateValue("incident_escalation_path_template.test", tfjsonpath.New("id")),
				},
			},
			{
				Config: testAccEscalationPathTemplateConfigV3(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("incident_escalation_path_template.test", plancheck.ResourceActionUpdate),
					},
					PostApplyPostRefresh: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					templateID.AddStateValue("incident_escalation_path_template.test", tfjsonpath.New("id")),
				},
				Check: resource.TestCheckResourceAttr("incident_escalation_path_template.test", "sequences.main.nodes.0.level.targets.0.interruption_level", "high"),
			},
		},
	})
}

// TestAccUpgradeEscalationPathTemplateV2Config is TestAccUpgradeEscalationPathV2Config for
// templates: a V2 config written by the last release plans no change on this one.
func TestAccUpgradeEscalationPathTemplateV2Config(t *testing.T) {
	useReleasedProviderNamespace(t)

	resource.Test(t, resource.TestCase{
		PreCheck: func() { testAccPreCheck(t) },
		Steps: []resource.TestStep{
			{
				ExternalProviders: map[string]resource.ExternalProvider{
					"incident": {
						Source:            "incident-io/incident",
						VersionConstraint: "= " + v7ProviderVersion,
					},
				},
				Config: releasedProviderRequirement() + testAccEscalationPathTemplateConfig(),
			},
			{
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Config:                   releasedProviderRequirement() + testAccEscalationPathTemplateConfig(),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}
