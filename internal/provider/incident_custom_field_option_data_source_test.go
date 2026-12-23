package provider

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"text/template"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/samber/lo"

	"github.com/incident-io/terraform-provider-incident/v7/internal/client"
)

// TestIncidentCustomFieldOptionDataSourcePagesToFindAValue covers a field with more options
// than one page holds: the list has no value filter, so an option on a later page is only
// found by walking the cursor, and a value on no page has to end the walk.
func TestIncidentCustomFieldOptionDataSourcePagesToFindAValue(t *testing.T) {
	const customFieldID = "01CUSTOMFIELD0000000000000"

	options := lo.Map([]string{"Payments", "Platform", "Security"}, func(value string, i int) client.CustomFieldOptionV1 {
		return client.CustomFieldOptionV1{
			Id:            "01OPTION" + value,
			CustomFieldId: customFieldID,
			SortKey:       int64(i),
			Value:         value,
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/custom_field_options", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("custom_field_id"); got != customFieldID {
			t.Errorf("want every page to ask for custom field %s, got %q", customFieldID, got)
		}

		// One option per page, whatever page_size asks for. An unknown cursor starts over.
		next := slices.IndexFunc(options, func(option client.CustomFieldOptionV1) bool {
			return option.Id == r.URL.Query().Get("after")
		}) + 1
		page := options[next:min(next+1, len(options))]

		meta := client.PaginationMetaResultV1{PageSize: 1}
		if len(page) > 0 {
			meta.After = lo.ToPtr(page[0].Id)
		}
		writeJSON(t, w, client.CustomFieldOptionsListResultV1{CustomFieldOptions: page, PaginationMeta: meta})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	t.Setenv("INCIDENT_ENDPOINT", server.URL)
	t.Setenv("INCIDENT_API_KEY", "test-key")

	resource.Test(t, resource.TestCase{
		IsUnitTest:               true,
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "incident_custom_field_option" "missing" {
  custom_field_id = "01CUSTOMFIELD0000000000000"
  value           = "Nobody"
}
`,
				ExpectError: wrapRe(`Custom field option not found`),
			},
			{
				Config: `
data "incident_custom_field_option" "last" {
  custom_field_id = "01CUSTOMFIELD0000000000000"
  value           = "Security"
}
`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.incident_custom_field_option.last", "id", "01OPTIONSecurity"),
					resource.TestCheckResourceAttr("data.incident_custom_field_option.last", "sort_key", "2"),
				),
			},
		},
	})
}

func TestAccIncidentCustomFieldOptionDataSource(t *testing.T) {
	// Searching by value and custom_field_type
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create and read
			{
				Config: testAccIncidentCustomFieldOptionDataSourceConfig(customFieldOptionDataSourceFixture{
					ResourceValue: customFieldOptionDefault().Value,
				}),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(
						"incident_custom_field_option.example", "value", customFieldOptionDefault().Value),
					resource.TestCheckResourceAttr(
						"data.incident_custom_field_option.by_value_and_custom_field_id", "value", customFieldOptionDefault().Value),
				),
			},
		},
	})
}

var customFieldOptionDataSourceTemplate = template.Must(template.New("incident_custom_field_option_data_source").Funcs(testTemplateFuncs()).Parse(`
resource "incident_custom_field" "affected_teams" {
  name        = {{ stableSuffix "Affected Teams" | quote }}
  description = "The teams that are affected by this incident."
  field_type  = "multi_select"
}

resource "incident_custom_field_option" "example" {
  custom_field_id = incident_custom_field.affected_teams.id
  value           = {{ quote .ResourceValue }}
}

data "incident_custom_field_option" "by_value_and_custom_field_id" {
  value  					= incident_custom_field_option.example.value
  custom_field_id = incident_custom_field_option.example.custom_field_id
}
`))

type customFieldOptionDataSourceFixture struct {
	ResourceValue string
}

func testAccIncidentCustomFieldOptionDataSourceConfig(payload customFieldOptionDataSourceFixture) string {
	var buf bytes.Buffer
	if err := customFieldOptionDataSourceTemplate.Execute(&buf, payload); err != nil {
		panic(err)
	}

	return buf.String()
}
