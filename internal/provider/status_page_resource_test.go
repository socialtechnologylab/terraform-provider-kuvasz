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

// TestAccStatusPage_lifecycle covers create, read, update-in-place, import and
// destroy, and pins the ordering of the monitors list: Kuvasz stores the
// references in the order they were given, so the list attribute is meaningful.
func TestAccStatusPage_lifecycle(t *testing.T) {
	suffix := acctest.RandomWithPrefix(AccNamePrefix + "-page")
	slug := sanitiseSlug(suffix)

	var createdID int64

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccStatusPageConfig(suffix, slug, `
  monitors = [
    "http:${kuvasz_http_monitor.a.name}",
    "push:${kuvasz_push_monitor.b.name}",
  ]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "slug", slug),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "public", "false"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.#", "2"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.0", "http:"+suffix+"-a"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.1", "push:"+suffix+"-b"),
					resource.TestCheckNoResourceAttr("kuvasz_status_page.test", "custom_logo_url"),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_status_page.test")
						createdID = id
						return err
					},
				),
			},
			{
				Config: testAccStatusPageConfig(suffix, slug, `
  monitors = [
    "http:${kuvasz_http_monitor.a.name}",
    "push:${kuvasz_push_monitor.b.name}",
  ]`),
				PlanOnly: true,
			},
			{
				// Reordering, removing a monitor, flipping visibility and adding
				// branding are all in-place updates.
				Config: testAccStatusPageConfig(suffix, slug+"-v2", `
  public          = true
  custom_logo_url = "https://example.com/logo.svg"
  monitors = [
    "push:${kuvasz_push_monitor.b.name}",
  ]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "slug", slug+"-v2"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "public", "true"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "custom_logo_url", "https://example.com/logo.svg"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.#", "1"),
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.0", "push:"+suffix+"-b"),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_status_page.test")
						if err != nil {
							return err
						}
						if id != createdID {
							return fmt.Errorf("status page was replaced: id %d became %d", createdID, id)
						}
						return nil
					},
				),
			},
			{
				Config: testAccStatusPageConfig(suffix, slug+"-v2", `
  public          = true
  custom_logo_url = "https://example.com/logo.svg"
  monitors = [
    "push:${kuvasz_push_monitor.b.name}",
  ]`),
				PlanOnly: true,
			},
			{
				ResourceName:      "kuvasz_status_page.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// TestAccStatusPage_unknownMonitorIsAnError is the important one.
//
// Kuvasz answers 201/200 for a status page that names a monitor it cannot
// resolve, storing only the references it understood. Left alone that produces
// a page that is silently missing a component and a plan that never converges,
// so the provider compares what it sent against what came back and fails.
func TestAccStatusPage_unknownMonitorIsAnError(t *testing.T) {
	suffix := acctest.RandomWithPrefix(AccNamePrefix + "-ghost")
	slug := sanitiseSlug(suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				// On create.
				Config: testAccStatusPageConfig(suffix, slug, `
  monitors = [
    "http:tfacc-monitor-that-does-not-exist",
    "http:${kuvasz_http_monitor.a.name}",
  ]`),
				ExpectError: regexp.MustCompile(`silently discarded 1 monitor reference`),
			},
			{
				// A valid configuration converges.
				Config: testAccStatusPageConfig(suffix, slug, `
  monitors = ["http:${kuvasz_http_monitor.a.name}"]`),
				Check: resource.TestCheckResourceAttr("kuvasz_status_page.test", "monitors.#", "1"),
			},
			{
				// And on update.
				Config: testAccStatusPageConfig(suffix, slug, `
  monitors = [
    "http:${kuvasz_http_monitor.a.name}",
    "push:tfacc-push-that-does-not-exist",
  ]`),
				ExpectError: regexp.MustCompile(`silently discarded 1 monitor reference`),
			},
		},
	})
}

// TestAccStatusPage_duplicateSlug asserts the 409 becomes a clean diagnostic.
func TestAccStatusPage_duplicateSlug(t *testing.T) {
	suffix := acctest.RandomWithPrefix(AccNamePrefix + "-dupslug")
	slug := sanitiseSlug(suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccStatusPageConfig(suffix, slug, ""),
			},
			{
				Config: testAccStatusPageConfig(suffix, slug, "") + fmt.Sprintf(`
resource "kuvasz_status_page" "clash" {
  title = "tfacc clash"
  slug  = %[1]q
}
`, slug),
				ExpectError: regexp.MustCompile(`Duplicate status page`),
			},
		},
	})
}

// TestAccStatusPage_removedOutOfBandIsRecreated covers the 404-on-read path:
// a page deleted behind Terraform's back must drop out of state and come back
// on the next apply, rather than failing the run.
func TestAccStatusPage_removedOutOfBandIsRecreated(t *testing.T) {
	suffix := acctest.RandomWithPrefix(AccNamePrefix + "-gone")
	slug := sanitiseSlug(suffix)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             checkAllDestroyed(t),
		Steps: []resource.TestStep{
			{
				Config: testAccStatusPageConfig(suffix, slug, ""),
			},
			{
				PreConfig: func() {
					c := testAccClient(t)
					pages, err := c.ListStatusPages(context.Background())
					if err != nil {
						t.Fatalf("listing status pages: %v", err)
					}
					for _, p := range pages {
						if p.Slug == slug {
							if err := c.DeleteStatusPage(context.Background(), p.ID); err != nil {
								t.Fatalf("deleting status page out of band: %v", err)
							}
							return
						}
					}
					t.Fatalf("status page %s not found", slug)
				},
				Config: testAccStatusPageConfig(suffix, slug, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("kuvasz_status_page.test", "slug", slug),
					func(s *terraform.State) error {
						id, err := resourceID(s, "kuvasz_status_page.test")
						if err != nil {
							return err
						}
						if _, err := testAccClient(t).GetStatusPage(context.Background(), id); err != nil {
							return fmt.Errorf("status page was not recreated: %w", err)
						}
						return nil
					},
				),
			},
		},
	})
}

// TestAccStatusPage_validation covers the plan-time guards, including duplicate
// monitor references: Kuvasz stores the list as a set and would silently
// deduplicate them, producing a permanent diff.
func TestAccStatusPage_validation(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: providerConfig + `
resource "kuvasz_status_page" "test" {
  title = "tfacc invalid"
  slug  = "Not A Valid Slug"
}`,
				ExpectError: regexp.MustCompile(`must be 1-50 characters`),
				PlanOnly:    true,
			},
			{
				Config: providerConfig + `
resource "kuvasz_status_page" "test" {
  title    = "tfacc invalid"
  slug     = "tfacc-invalid-ref"
  monitors = ["no-type-prefix"]
}`,
				ExpectError: regexp.MustCompile(`must be a monitor reference`),
				PlanOnly:    true,
			},
			{
				Config: providerConfig + `
resource "kuvasz_status_page" "test" {
  title    = "tfacc invalid"
  slug     = "tfacc-invalid-dup"
  monitors = ["http:a", "http:a"]
}`,
				ExpectError: regexp.MustCompile(`duplicate`),
				PlanOnly:    true,
			},
		},
	})
}

// sanitiseSlug turns a generated test name into something the slug pattern
// accepts (lowercase letters, digits, hyphens and underscores, max 50 chars).
func sanitiseSlug(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		case r >= 'A' && r <= 'Z':
			out = append(out, r+('a'-'A'))
		default:
			out = append(out, '-')
		}
	}
	// Leave room for the "-v2" suffix the update step appends.
	if len(out) > 45 {
		out = out[:45]
	}
	return string(out)
}

// testAccStatusPageConfig builds a page plus the two monitors it can reference.
func testAccStatusPageConfig(suffix, slug, extra string) string {
	return providerConfig + fmt.Sprintf(`
resource "kuvasz_http_monitor" "a" {
  name                  = "%[1]s-a"
  url                   = "https://example.com"
  uptime_check_interval = 60
}

resource "kuvasz_push_monitor" "b" {
  name               = "%[1]s-b"
  heartbeat_interval = 3600
  grace_period       = 60
  client_secret      = "%[1]s-secret-padding-padding-padding"
}

resource "kuvasz_status_page" "test" {
  title = "%[1]s"
  slug  = %[2]q
%[3]s
}
`, suffix, slug, extra)
}

// compile-time assertion that the test file uses the client package.
var _ = client.KindStatusPage
