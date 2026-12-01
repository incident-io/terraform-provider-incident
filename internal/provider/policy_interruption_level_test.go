package provider

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// policyReadinessNames are the attributes each set of readiness rules can be written under.
var policyReadinessNames = []string{
	"high_interruption_level", "high_urgency", "low_interruption_level", "low_urgency",
}

func readinessRule(method string, maxDelay int64) incidentPolicyReadinessRule {
	return incidentPolicyReadinessRule{
		MethodTypes:     []types.String{types.StringValue(method)},
		MaxDelaySeconds: types.Int64Value(maxDelay),
	}
}

func apiReadinessRule(method string, maxDelay int64) client.PolicyReadinessRuleV2 {
	return client.PolicyReadinessRuleV2{
		MethodTypes:     []client.PolicyReadinessRuleV2MethodTypes{client.PolicyReadinessRuleV2MethodTypes(method)},
		MaxDelaySeconds: lo.ToPtr(maxDelay),
	}
}

// readinessNamesSet lists the readiness attributes a model sets.
func readinessNamesSet(readiness *incidentPolicyOnCallReadiness) []string {
	return lo.Filter(policyReadinessNames, func(name string, _ int) bool {
		switch name {
		case "high_interruption_level":
			return readiness.HighInterruptionLevel != nil
		case "high_urgency":
			return readiness.HighUrgency != nil
		case "low_interruption_level":
			return readiness.LowInterruptionLevel != nil
		default:
			return readiness.LowUrgency != nil
		}
	})
}

// TestPolicyReadinessKeepsConfigNames reads an API answer, which carries every name,
// against priors that use the old names, the new names or both. State must use the
// names the prior did, or the next plan shows a diff. An import has no prior names, so it
// gets the new ones.
func TestPolicyReadinessKeepsConfigNames(t *testing.T) {
	high := []incidentPolicyReadinessRule{readinessRule("phone", 300)}
	low := []incidentPolicyReadinessRule{readinessRule("email", 900)}

	policy := client.PolicyV2{
		Id:         "01POLICY",
		Name:       "Responders can be reached",
		Status:     client.PolicyV2StatusEnabled,
		PolicyType: client.PolicyV2PolicyTypeOnCallReadiness,
		Conditions: []client.ConditionGroupV2{},
		OnCallReadiness: &client.PolicyOnCallReadinessV2{
			HighInterruptionLevel: []client.PolicyReadinessRuleV2{apiReadinessRule("phone", 300)},
			HighUrgency:           lo.ToPtr([]client.PolicyReadinessRuleV2{apiReadinessRule("phone", 300)}),
			LowInterruptionLevel:  []client.PolicyReadinessRuleV2{apiReadinessRule("email", 900)},
			LowUrgency:            lo.ToPtr([]client.PolicyReadinessRuleV2{apiReadinessRule("email", 900)}),
		},
	}

	prior := func(readiness *incidentPolicyOnCallReadiness) *incidentPolicyResourceModel {
		return &incidentPolicyResourceModel{
			ID:              types.StringValue("01POLICY"),
			PolicyType:      types.StringValue("on_call_readiness"),
			OnCallReadiness: readiness,
		}
	}

	cases := []struct {
		name  string
		prior *incidentPolicyResourceModel
		want  []string
	}{
		{
			name:  "old names only",
			prior: prior(&incidentPolicyOnCallReadiness{HighUrgency: high, LowUrgency: low}),
			want:  []string{"high_urgency", "low_urgency"},
		},
		{
			name:  "new names only",
			prior: prior(&incidentPolicyOnCallReadiness{HighInterruptionLevel: high, LowInterruptionLevel: low}),
			want:  []string{"high_interruption_level", "low_interruption_level"},
		},
		{
			name: "both names",
			prior: prior(&incidentPolicyOnCallReadiness{
				HighInterruptionLevel: high, HighUrgency: high, LowInterruptionLevel: low, LowUrgency: low,
			}),
			want: policyReadinessNames,
		},
		{
			name:  "one name each",
			prior: prior(&incidentPolicyOnCallReadiness{HighUrgency: high, LowInterruptionLevel: low}),
			want:  []string{"high_urgency", "low_interruption_level"},
		},
		{
			name:  "import",
			prior: importPrior(),
			want:  []string{"high_interruption_level", "low_interruption_level"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := policyFromAPI(policy, tc.prior)
			if model.OnCallReadiness == nil {
				t.Fatal("on_call_readiness was dropped")
			}

			if got := readinessNamesSet(model.OnCallReadiness); !lo.ElementsMatch(got, tc.want) {
				t.Errorf("got names %v, want %v", got, tc.want)
			}
			if got := model.OnCallReadiness.highRules(); len(got) != 1 || got[0].MethodTypes[0].ValueString() != "phone" {
				t.Errorf("got high rules %+v, want the phone rule", got)
			}
			if got := model.OnCallReadiness.lowRules(); len(got) != 1 || got[0].MethodTypes[0].ValueString() != "email" {
				t.Errorf("got low rules %+v, want the email rule", got)
			}
		})
	}
}

// TestPolicyReadinessPayloadUsesNewNames covers the write side: whichever names a config
// uses, the rules go to the API under the new ones.
func TestPolicyReadinessPayloadUsesNewNames(t *testing.T) {
	high := []incidentPolicyReadinessRule{readinessRule("phone", 300)}
	low := []incidentPolicyReadinessRule{readinessRule("email", 900)}

	for name, readiness := range map[string]*incidentPolicyOnCallReadiness{
		"old names only": {HighUrgency: high, LowUrgency: low},
		"new names only": {HighInterruptionLevel: high, LowInterruptionLevel: low},
		"both names":     {HighInterruptionLevel: high, HighUrgency: high, LowInterruptionLevel: low, LowUrgency: low},
	} {
		t.Run(name, func(t *testing.T) {
			payload := readiness.toPayload()

			if payload.HighUrgency != nil || payload.LowUrgency != nil {
				t.Errorf("sent the deprecated names: %+v", payload)
			}
			if payload.HighInterruptionLevel == nil || len(*payload.HighInterruptionLevel) != 1 {
				t.Errorf("got high_interruption_level %+v, want one rule", payload.HighInterruptionLevel)
			}
			if payload.LowInterruptionLevel == nil || len(*payload.LowInterruptionLevel) != 1 {
				t.Errorf("got low_interruption_level %+v, want one rule", payload.LowInterruptionLevel)
			}
		})
	}
}

type readinessConfigCase struct {
	name string
	// block is the body of on_call_readiness.
	block string
	// wantNames are the readiness attributes state should hold after the apply.
	wantNames []string
	errRe     string
}

var readinessConfigCases = []readinessConfigCase{
	{
		name: "old names only",
		block: `
    high_urgency = [{ method_types = ["phone"], max_delay_seconds = 300 }]
    low_urgency  = [{ method_types = ["email"], max_delay_seconds = 900 }]`,
		wantNames: []string{"high_urgency", "low_urgency"},
	},
	{
		name: "new names only",
		block: `
    high_interruption_level = [{ method_types = ["phone"], max_delay_seconds = 300 }]
    low_interruption_level  = [{ method_types = ["email"], max_delay_seconds = 900 }]`,
		wantNames: []string{"high_interruption_level", "low_interruption_level"},
	},
	{
		name: "both names matching",
		block: `
    high_urgency            = [{ method_types = ["phone"], max_delay_seconds = 300 }]
    high_interruption_level = [{ method_types = ["phone"], max_delay_seconds = 300 }]
    low_urgency             = [{ method_types = ["email"], max_delay_seconds = 900 }]
    low_interruption_level  = [{ method_types = ["email"], max_delay_seconds = 900 }]`,
		wantNames: policyReadinessNames,
	},
	{
		name: "both names mismatched",
		block: `
    high_urgency            = [{ method_types = ["phone"], max_delay_seconds = 300 }]
    high_interruption_level = [{ method_types = ["sms"], max_delay_seconds = 300 }]`,
		errRe: "high_urgency has been renamed to high_interruption_level, and the two set different rules",
	},
	{
		name: "low names mismatched",
		block: `
    low_urgency            = [{ method_types = ["email"], max_delay_seconds = 900 }]
    low_interruption_level = [{ method_types = ["email"], max_delay_seconds = 600 }]`,
		errRe: "low_urgency has been renamed to low_interruption_level, and the two set different rules",
	},
}

func readinessConfig(block string) string {
	return fmt.Sprintf(`
resource "incident_policy" "test" {
  name             = "Responders can be reached"
  description      = "Test"
  condition_groups = []

  on_call_readiness = {%s
  }
}
`, block)
}

// checkReadinessNames checks that state holds rules under exactly the given names.
func checkReadinessNames(want []string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources["incident_policy.test"]
		if !ok {
			return fmt.Errorf("incident_policy.test not in state")
		}

		for _, name := range policyReadinessNames {
			count := rs.Primary.Attributes["on_call_readiness."+name+".#"]
			set := count != "" && count != "0"
			if set != lo.Contains(want, name) {
				return fmt.Errorf("on_call_readiness.%s has %q rules, want it set: %t", name, count, !set)
			}
		}

		return nil
	}
}

// TestPolicyReadinessNamesPlanOnly checks validation without an API: a pair whose two
// names disagree fails the plan.
func TestPolicyReadinessNamesPlanOnly(t *testing.T) {
	for _, tc := range readinessConfigCases {
		t.Run(tc.name, func(t *testing.T) {
			step := resource.TestStep{Config: readinessConfig(tc.block), PlanOnly: true}
			if tc.errRe == "" {
				step.ExpectNonEmptyPlan = true
			} else {
				step.ExpectError = wrapRe(tc.errRe)
			}

			resource.Test(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps:                    []resource.TestStep{step},
			})
		})
	}
}

// TestPolicyReadinessNamesFakeAPI applies each config against a fake API that answers
// with all four names, as the real one does. resource.Test plans again after every apply,
// so a config whose names don't survive the round trip fails on a non-empty plan. Each
// case then switches to the other names, which must apply cleanly too.
func TestPolicyReadinessNamesFakeAPI(t *testing.T) {
	newNames := readinessConfigCases[1]

	for _, tc := range readinessConfigCases {
		t.Run(tc.name, func(t *testing.T) {
			fake, url := startFakePolicyStore(t)
			t.Setenv("INCIDENT_ENDPOINT", url)
			t.Setenv("INCIDENT_API_KEY", "test-key")

			sentNewNames := func(*terraform.State) error {
				sent := fake.sent()
				if sent == nil {
					return fmt.Errorf("no readiness rules were sent")
				}
				if sent.HighUrgency != nil || sent.LowUrgency != nil {
					return fmt.Errorf("sent the deprecated names")
				}
				if sent.HighInterruptionLevel == nil || sent.LowInterruptionLevel == nil {
					return fmt.Errorf("did not send both interruption levels")
				}
				return nil
			}

			steps := []resource.TestStep{{Config: readinessConfig(tc.block)}}
			if tc.errRe != "" {
				steps[0].ExpectError = wrapRe(tc.errRe)
			} else {
				steps[0].Check = resource.ComposeAggregateTestCheckFunc(
					checkReadinessNames(tc.wantNames),
					sentNewNames,
					resource.TestCheckResourceAttr("incident_policy.test", "policy_type", "on_call_readiness"),
				)

				// Moving to the other names must apply cleanly too.
				other := newNames
				if strings.Join(tc.wantNames, ",") == strings.Join(newNames.wantNames, ",") {
					other = readinessConfigCases[0]
				}
				steps = append(steps, resource.TestStep{
					Config: readinessConfig(other.block),
					Check:  resource.ComposeAggregateTestCheckFunc(checkReadinessNames(other.wantNames), sentNewNames),
				})
			}

			resource.Test(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				Steps:                    steps,
			})
		})
	}
}

// TestPolicyReadinessImportFakeAPI imports a readiness policy. An import has no config to
// take names from, so it uses the new ones: a config on the new names then plans no
// change, and one on the old names makes a single in-place update to move state across.
//
// It imports with an import block rather than ImportState: an ImportStatePersist step runs
// against the raw config, without the provider source the harness adds to other steps, and
// OpenTofu then can't match the provider to the one the working directory was set up with.
func TestPolicyReadinessImportFakeAPI(t *testing.T) {
	for _, tc := range readinessConfigCases[:2] {
		t.Run(tc.name, func(t *testing.T) {
			fake, url := startFakePolicyStore(t)
			t.Setenv("INCIDENT_ENDPOINT", url)
			t.Setenv("INCIDENT_API_KEY", "test-key")

			seeded := fake.seed("Responders can be reached",
				[]client.PolicyReadinessRuleV2{apiReadinessRule("phone", 300)},
				[]client.PolicyReadinessRuleV2{apiReadinessRule("email", 900)})

			config := readinessConfig(tc.block)
			importConfig := config + fmt.Sprintf(`
import {
  to = incident_policy.test
  id = %q
}
`, seeded.Id)

			wantAction := plancheck.ResourceActionUpdate
			if tc.name == "new names only" {
				wantAction = plancheck.ResourceActionNoop
			}

			resource.Test(t, resource.TestCase{
				IsUnitTest:               true,
				ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
				TerraformVersionChecks: []tfversion.TerraformVersionCheck{
					tfversion.SkipBelow(tfversion.Version1_5_0),
				},
				Steps: []resource.TestStep{
					{
						Config: importConfig,
						ConfigPlanChecks: resource.ConfigPlanChecks{
							PreApply: []plancheck.PlanCheck{
								plancheck.ExpectResourceAction("incident_policy.test", wantAction),
							},
						},
						Check: resource.ComposeAggregateTestCheckFunc(
							checkReadinessNames(tc.wantNames),
							resource.TestCheckResourceAttr("incident_policy.test", "id", seeded.Id),
						),
					},
					{
						Config:   config,
						PlanOnly: true,
					},
				},
			})
		})
	}
}
