package provider

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

// TestAccHTTPMonitor_lifecycle walks a monitor through create, read,
// update-in-place, import and destroy, and asserts that the ID survives the
// update (Kuvasz can change every attribute in place, including the name).
func TestAccHTTPMonitor_lifecycle(t *testing.T) {
	name := acctest.RandomWithPrefix(AccNamePrefix + "-http")
	renamed := name + "-renamed"

	var createdID int64

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccHTTPMonitorConfigBasic(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "name", name),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "url", "https://example.com"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "uptime_check_interval", "60"),
					// Defaults the API injects must be modelled, otherwise every
					// plan shows a diff for them.
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "enabled", "true"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_method", "GET"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "follow_redirects", "true"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "force_no_cache", "true"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "latency_history_enabled", "true"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "ssl_check_enabled", "false"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "ssl_expiry_threshold", "30"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "failure_count_threshold", "1"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "integrations.#", "0"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_status_codes.#", "0"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_headers.%", "0"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_headers.%", "0"),
					resource.TestCheckNoResourceAttr("kuvasz_http_monitor.test", "expected_keyword"),
					resource.TestCheckResourceAttrSet("kuvasz_http_monitor.test", "id"),
					resource.TestCheckResourceAttrSet("kuvasz_http_monitor.test", "created_at"),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_http_monitor.test")
						createdID = id
						return err
					},
				),
			},
			{
				// A second plan of the same configuration must be empty. This is
				// the regression test for API-injected defaults.
				Config:   testAccHTTPMonitorConfigBasic(name),
				PlanOnly: true,
			},
			{
				Config: testAccHTTPMonitorConfigFull(renamed),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "name", renamed),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_method", "POST"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_body", `{"probe":"terraform"}`),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_headers.Content-Type", "application/json"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_status_codes.#", "2"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_status_codes.0", "200"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_keyword", "Example Domain"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_keyword_case_sensitive", "true"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "response_time_threshold_millis", "5000"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "failure_count_threshold", "3"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "enabled", "false"),
					// Renaming and re-pointing a monitor is an in-place update:
					// the object keeps its identity and its history.
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_http_monitor.test")
						if err != nil {
							return err
						}
						if id != createdID {
							return fmt.Errorf("monitor was replaced: id %d became %d", createdID, id)
						}
						return nil
					},
				),
			},
			{
				Config:   testAccHTTPMonitorConfigFull(renamed),
				PlanOnly: true,
			},
			{
				// Clearing optional fields must actually clear them server side.
				Config: testAccHTTPMonitorConfigBasic(renamed),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("kuvasz_http_monitor.test", "expected_keyword"),
					resource.TestCheckNoResourceAttr("kuvasz_http_monitor.test", "request_body"),
					resource.TestCheckNoResourceAttr("kuvasz_http_monitor.test", "response_time_threshold_millis"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "request_headers.%", "0"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "expected_status_codes.#", "0"),
				),
			},
			{
				ResourceName:      "kuvasz_http_monitor.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccHTTPMonitor_driftIsDetected mutates the monitor outside Terraform and
// asserts the next plan is not empty.
func TestAccHTTPMonitor_driftIsDetected(t *testing.T) {
	name := acctest.RandomWithPrefix(AccNamePrefix + "-drift")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccHTTPMonitorConfigBasic(name),
			},
			{
				PreConfig: func() {
					c := testAccClient(t)
					monitors, err := c.ListHTTPMonitors(context.Background())
					if err != nil {
						t.Fatalf("listing monitors: %v", err)
					}
					for _, m := range monitors {
						if m.Name != name {
							continue
						}
						// The write payload must be complete: Kuvasz rejects an
						// explicit null for requestHeaders/expectedHeaders and
						// requires failureCountThreshold > 0, which is why the
						// provider always normalises collections to empty rather
						// than leaving them nil.
						if _, err := c.UpdateHTTPMonitor(context.Background(), m.ID, client.HTTPMonitorWrite{
							Name:                  name,
							URL:                   "https://drifted.example.com",
							UptimeCheckInterval:   900,
							Enabled:               false,
							RequestMethod:         "GET",
							SSLExpiryThreshold:    30,
							FailureCountThreshold: 1,
							Integrations:          []string{},
							ExpectedStatusCodes:   []int32{},
							RequestHeaders:        map[string]string{},
							ExpectedHeaders:       map[string]string{},
						}); err != nil {
							t.Fatalf("provoking drift: %v", err)
						}
						return
					}
					t.Fatalf("monitor %s not found", name)
				},
				Config:             testAccHTTPMonitorConfigBasic(name),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// And the drift is corrected by the next apply.
				Config: testAccHTTPMonitorConfigBasic(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "url", "https://example.com"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "uptime_check_interval", "60"),
					resource.TestCheckResourceAttr("kuvasz_http_monitor.test", "enabled", "true"),
				),
			},
		},
	})
}

// TestAccHTTPMonitor_duplicateName asserts the 409 from Kuvasz becomes a clean
// Terraform diagnostic rather than a raw HTTP error.
func TestAccHTTPMonitor_duplicateName(t *testing.T) {
	name := acctest.RandomWithPrefix(AccNamePrefix + "-dup")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccHTTPMonitorConfigBasic(name),
			},
			{
				Config:      testAccHTTPMonitorConfigBasic(name) + testAccHTTPMonitorConfigClash(name),
				ExpectError: regexp.MustCompile(`Duplicate HTTP monitor`),
			},
		},
	})
}

// TestAccHTTPMonitor_validation checks the schema-level guards, which fail at
// plan time and so never reach the API.
func TestAccHTTPMonitor_validation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "kuvasz_http_monitor" "test" {
  name                  = "tfacc-invalid"
  url                   = "not-a-url"
  uptime_check_interval = 60
}`,
				ExpectError: regexp.MustCompile(`must be an absolute http`),
				PlanOnly:    true,
			},
			{
				Config: providerConfig + `
resource "kuvasz_http_monitor" "test" {
  name                  = "tfacc-invalid"
  url                   = "https://example.com"
  uptime_check_interval = 1
}`,
				ExpectError: regexp.MustCompile(`at least 5`),
				PlanOnly:    true,
			},
			{
				Config: providerConfig + `
resource "kuvasz_http_monitor" "test" {
  name                  = "tfacc-invalid"
  url                   = "https://example.com"
  uptime_check_interval = 60
  request_method        = "TRACE"
}`,
				ExpectError: regexp.MustCompile(`value must be one of`),
				PlanOnly:    true,
			},
		},
	})
}

func testAccHTTPMonitorConfigBasic(name string) string {
	return providerConfig + fmt.Sprintf(`
resource "kuvasz_http_monitor" "test" {
  name                  = %[1]q
  url                   = "https://example.com"
  uptime_check_interval = 60
}
`, name)
}

func testAccHTTPMonitorConfigFull(name string) string {
	return providerConfig + fmt.Sprintf(`
resource "kuvasz_http_monitor" "test" {
  name                            = %[1]q
  url                             = "https://example.com/echo"
  uptime_check_interval           = 120
  enabled                         = false
  request_method                  = "POST"
  request_body                    = jsonencode({ probe = "terraform" })
  request_headers                 = { "Content-Type" = "application/json" }
  expected_status_codes           = [200, 201]
  expected_keyword                = "Example Domain"
  expected_keyword_case_sensitive = true
  expected_headers                = { "Content-Type" = "text/html" }
  response_time_threshold_millis  = 5000
  failure_count_threshold         = 3
  follow_redirects                = false
  force_no_cache                  = false
  ssl_check_enabled               = true
  ssl_expiry_threshold            = 14
  latency_history_enabled         = false
  sensitive_url                   = true
}
`, name)
}

func testAccHTTPMonitorConfigClash(name string) string {
	return fmt.Sprintf(`
resource "kuvasz_http_monitor" "clash" {
  name                  = %[1]q
  url                   = "https://example.net"
  uptime_check_interval = 60
}
`, name)
}
