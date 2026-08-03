package provider

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

// AccNamePrefix is prepended to every object the acceptance tests create.
//
// The tests are meant to be run against a real Kuvasz instance, quite possibly
// one that also holds monitors somebody depends on, so everything they touch is
// namespaced and everything they create is destroyed again.
const AccNamePrefix = "tfacc"

// testAccProtoV6ProviderFactories serves the provider in-process for the test
// framework.
var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"kuvasz": providerserver.NewProtocol6WithError(New("test")()),
}

// testAccPreCheck fails fast when the environment is not set up, so that a
// missing variable does not look like a provider bug.
func testAccPreCheck(t *testing.T) {
	t.Helper()
	for _, key := range []string{EnvEndpoint, EnvAPIKey} {
		if os.Getenv(key) == "" {
			t.Fatalf("%s must be set for acceptance tests", key)
		}
	}
}

// testAccClient builds a client from the environment for out-of-band checks
// (verifying destruction, provoking drift).
func testAccClient(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.New(os.Getenv(EnvEndpoint), os.Getenv(EnvAPIKey))
	if err != nil {
		t.Fatalf("building test client: %v", err)
	}
	return c
}

// resourceID pulls the Kuvasz ID out of the Terraform state for a resource.
func resourceID(state *terraform.State, name string) (int64, error) {
	rs, ok := state.RootModule().Resources[name]
	if !ok {
		return 0, fmt.Errorf("%s is not in state", name)
	}
	return parseID(rs.Primary.ID)
}

// checkAllDestroyed asserts that nothing the configuration created is left on
// the instance.
func checkAllDestroyed(t *testing.T) func(*terraform.State) error {
	t.Helper()
	return func(state *terraform.State) error {
		c := testAccClient(t)
		ctx := context.Background()

		for name, rs := range state.RootModule().Resources {
			id, err := parseID(rs.Primary.ID)
			if err != nil {
				continue
			}
			var getErr error
			switch rs.Type {
			case "kuvasz_http_monitor":
				_, getErr = c.GetHTTPMonitor(ctx, id)
			case "kuvasz_push_monitor":
				_, getErr = c.GetPushMonitor(ctx, id)
			case "kuvasz_status_page":
				_, getErr = c.GetStatusPage(ctx, id)
			default:
				continue
			}
			if getErr == nil {
				return fmt.Errorf("%s (id %d) still exists after destroy", name, id)
			}
			if !client.IsNotFound(getErr) {
				return fmt.Errorf("checking %s (id %d): %w", name, id, getErr)
			}
		}
		return nil
	}
}

// providerConfig is prepended to every acceptance test configuration. The
// provider reads its endpoint and API key from the environment, so nothing
// sensitive appears in the test source.
const providerConfig = `
provider "kuvasz" {}
`
