package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	accPushSecret        = "tfacc-push-secret-00000000000000000000"
	accPushSecretRotated = "tfacc-push-secret-11111111111111111111"
)

// TestAccPushMonitor_lifecycle covers create, read, update-in-place (including
// rotating the client secret), import and destroy, and checks that ping_url is
// derived from the endpoint and the secret.
func TestAccPushMonitor_lifecycle(t *testing.T) {
	name := acctest.RandomWithPrefix(AccNamePrefix + "-push")
	renamed := name + "-renamed"

	var createdID int64

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccPushMonitorConfig(name, 3600, 300, accPushSecret, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "name", name),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "heartbeat_interval", "3600"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "grace_period", "300"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "enabled", "true"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "failure_count_threshold", "1"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "integrations.#", "0"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "ping_url",
						expectedPingURL(accPushSecret)),
					resource.TestCheckResourceAttrSet("kuvasz_push_monitor.test", "created_at"),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_push_monitor.test")
						createdID = id
						return err
					},
				),
			},
			{
				Config:   testAccPushMonitorConfig(name, 3600, 300, accPushSecret, ""),
				PlanOnly: true,
			},
			{
				// A heartbeat sent to ping_url must actually register.
				PreConfig: func() {
					pingOnce(t, expectedPingURL(accPushSecret))
				},
				Config: testAccPushMonitorConfig(name, 3600, 300, accPushSecret, ""),
				Check: resource.TestCheckResourceAttr(
					"kuvasz_push_monitor.test", "uptime_status", "UP"),
			},
			{
				// Rotating the secret is an in-place update; ping_url follows.
				Config: testAccPushMonitorConfig(renamed, 600, 60, accPushSecretRotated,
					"  enabled                 = false\n  failure_count_threshold = 4\n"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "name", renamed),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "heartbeat_interval", "600"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "grace_period", "60"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "enabled", "false"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "failure_count_threshold", "4"),
					resource.TestCheckResourceAttr("kuvasz_push_monitor.test", "ping_url",
						expectedPingURL(accPushSecretRotated)),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_push_monitor.test")
						if err != nil {
							return err
						}
						if id != createdID {
							return fmt.Errorf("push monitor was replaced: id %d became %d", createdID, id)
						}
						return nil
					},
				),
			},
			{
				Config:   testAccPushMonitorConfig(renamed, 600, 60, accPushSecretRotated, "  enabled                 = false\n  failure_count_threshold = 4\n"),
				PlanOnly: true,
			},
			{
				ResourceName:      "kuvasz_push_monitor.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccPushMonitor_shortSecretFailsAtPlanTime is the point of validating the
// length in the schema: the operator finds out during plan, not halfway through
// an apply.
func TestAccPushMonitor_shortSecretFailsAtPlanTime(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "kuvasz_push_monitor" "test" {
  name               = "tfacc-short-secret"
  heartbeat_interval = 3600
  grace_period       = 60
  client_secret      = "too-short"
}`,
				ExpectError: regexp.MustCompile(`at least 36`),
				PlanOnly:    true,
			},
			{
				Config: providerConfig + `
resource "kuvasz_push_monitor" "test" {
  name               = "tfacc-short-interval"
  heartbeat_interval = 5
  grace_period       = 60
  client_secret      = "` + accPushSecret + `"
}`,
				ExpectError: regexp.MustCompile(`at least 10`),
				PlanOnly:    true,
			},
		},
	})
}

func expectedPingURL(secret string) string {
	return os.Getenv(EnvEndpoint) + "/api/v2/push-monitors/heartbeats/" + secret
}

func pingOnce(t *testing.T, url string) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, nil)
	if err != nil {
		t.Fatalf("building heartbeat request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("sending heartbeat: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		t.Fatalf("heartbeat returned HTTP %d", resp.StatusCode)
	}
}

func testAccPushMonitorConfig(name string, interval, grace int, secret, extra string) string {
	return providerConfig + fmt.Sprintf(`
resource "kuvasz_push_monitor" "test" {
  name                    = %[1]q
  heartbeat_interval      = %[2]d
  grace_period            = %[3]d
  client_secret           = %[4]q
%[5]s}
`, name, interval, grace, secret, extra)
}
