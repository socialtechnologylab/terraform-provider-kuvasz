// Package provider implements the Terraform provider for Kuvasz Uptime.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/function"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

// Environment variables used as fallbacks for the provider configuration.
const (
	EnvEndpoint = "KUVASZ_ENDPOINT"
	EnvAPIKey   = "KUVASZ_API_KEY"
)

// Ensure the implementation satisfies the framework interfaces.
var _ provider.Provider = (*kuvaszProvider)(nil)

type kuvaszProvider struct {
	// version is set by the release build via ldflags / main.go.
	version string
}

// New returns a function that builds the provider, as required by providerserver.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &kuvaszProvider{version: version}
	}
}

type providerModel struct {
	Endpoint types.String `tfsdk:"endpoint"`
	APIKey   types.String `tfsdk:"api_key"`
}

func (p *kuvaszProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "kuvasz"
	resp.Version = p.version
}

func (p *kuvaszProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages monitors and status pages on a self-hosted " +
			"[Kuvasz Uptime](https://kuvasz-uptime.dev) instance through its v2 HTTP API.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Base URL of the Kuvasz instance, for example `https://uptime.example.com`. " +
					"Do not include the `/api/v2` path, the provider appends it. " +
					"May also be set with the `" + EnvEndpoint + "` environment variable.",
			},
			"api_key": schema.StringAttribute{
				Optional:  true,
				Sensitive: true,
				MarkdownDescription: "API key of the Kuvasz instance, sent as the `X-API-KEY` header. " +
					"May also be set with the `" + EnvAPIKey + "` environment variable, which is the " +
					"recommended way to supply it.",
			},
		},
	}
}

func (p *kuvaszProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.Endpoint.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Kuvasz endpoint is not known at plan time",
			"The provider cannot be configured from a value that is only known after apply. "+
				"Use a literal, a variable, or the "+EnvEndpoint+" environment variable.",
		)
	}
	if config.APIKey.IsUnknown() {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_key"),
			"Kuvasz API key is not known at plan time",
			"The provider cannot be configured from a value that is only known after apply. "+
				"Use a variable, or the "+EnvAPIKey+" environment variable.",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	endpoint := os.Getenv(EnvEndpoint)
	if !config.Endpoint.IsNull() {
		endpoint = config.Endpoint.ValueString()
	}
	apiKey := os.Getenv(EnvAPIKey)
	if !config.APIKey.IsNull() {
		apiKey = config.APIKey.ValueString()
	}

	if endpoint == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Missing Kuvasz endpoint",
			"Set the provider's `endpoint` argument to the base URL of your Kuvasz instance "+
				"(for example `https://uptime.example.com`), or export "+EnvEndpoint+".",
		)
	}
	if apiKey == "" {
		resp.Diagnostics.AddAttributeError(
			path.Root("api_key"),
			"Missing Kuvasz API key",
			"Set the provider's `api_key` argument, or export "+EnvAPIKey+".",
		)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	c, err := client.New(endpoint, apiKey, client.WithUserAgent("terraform-provider-kuvasz/"+p.version))
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("endpoint"),
			"Invalid Kuvasz endpoint",
			err.Error(),
		)
		return
	}

	resp.DataSourceData = c
	resp.ResourceData = c
}

func (p *kuvaszProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewHTTPMonitorResource,
		NewPushMonitorResource,
		NewStatusPageResource,
	}
}

func (p *kuvaszProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

func (p *kuvaszProvider) Functions(_ context.Context) []func() function.Function {
	return nil
}
