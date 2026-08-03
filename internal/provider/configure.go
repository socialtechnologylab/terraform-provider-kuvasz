package provider

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

// configureClient unpacks the *client.Client the provider handed to the
// resource. req.ProviderData is nil during validation and early plan phases,
// which is normal and must not be reported as an error.
func configureClient(req resource.ConfigureRequest, resp *resource.ConfigureResponse) *client.Client {
	if req.ProviderData == nil {
		return nil
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected provider data",
			fmt.Sprintf("Expected *client.Client, got %T. This is a bug in the provider; please report it.", req.ProviderData),
		)
		return nil
	}
	return c
}
