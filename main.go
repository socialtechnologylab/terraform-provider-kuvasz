// terraform-provider-kuvasz is a Terraform provider for Kuvasz Uptime, a
// self-hosted uptime monitoring service.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/provider"
)

// version is overridden at release time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "set to true to run the provider with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/socialtechnologylab/kuvasz",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err.Error())
	}
}
