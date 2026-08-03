package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/mapdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

var (
	_ resource.Resource                = (*httpMonitorResource)(nil)
	_ resource.ResourceWithConfigure   = (*httpMonitorResource)(nil)
	_ resource.ResourceWithImportState = (*httpMonitorResource)(nil)
)

// httpMethods mirrors the HttpMethod enum of the API.
var httpMethods = []string{"GET", "HEAD", "POST", "PUT", "DELETE", "PATCH", "OPTIONS"}

// urlPattern mirrors the server side constraint on monitor URLs.
var urlPattern = regexp.MustCompile(`^(https?)://[-a-zA-Z0-9+&@#/%?=~_|!:,.;]*[-a-zA-Z0-9+&@#/%=~_|]`)

// NewHTTPMonitorResource returns the kuvasz_http_monitor resource.
func NewHTTPMonitorResource() resource.Resource { return &httpMonitorResource{} }

type httpMonitorResource struct {
	client *client.Client
}

type httpMonitorModel struct {
	ID                           types.String `tfsdk:"id"`
	Name                         types.String `tfsdk:"name"`
	URL                          types.String `tfsdk:"url"`
	SensitiveURL                 types.Bool   `tfsdk:"sensitive_url"`
	UptimeCheckInterval          types.Int64  `tfsdk:"uptime_check_interval"`
	Enabled                      types.Bool   `tfsdk:"enabled"`
	SSLCheckEnabled              types.Bool   `tfsdk:"ssl_check_enabled"`
	RequestMethod                types.String `tfsdk:"request_method"`
	RequestBody                  types.String `tfsdk:"request_body"`
	RequestHeaders               types.Map    `tfsdk:"request_headers"`
	ExpectedStatusCodes          types.List   `tfsdk:"expected_status_codes"`
	ExpectedKeyword              types.String `tfsdk:"expected_keyword"`
	ExpectedKeywordCaseSensitive types.Bool   `tfsdk:"expected_keyword_case_sensitive"`
	ExpectedKeywordNegated       types.Bool   `tfsdk:"expected_keyword_negated"`
	ExpectedHeaders              types.Map    `tfsdk:"expected_headers"`
	ResponseTimeThresholdMillis  types.Int64  `tfsdk:"response_time_threshold_millis"`
	FailureCountThreshold        types.Int64  `tfsdk:"failure_count_threshold"`
	FollowRedirects              types.Bool   `tfsdk:"follow_redirects"`
	ForceNoCache                 types.Bool   `tfsdk:"force_no_cache"`
	SSLExpiryThreshold           types.Int64  `tfsdk:"ssl_expiry_threshold"`
	LatencyHistoryEnabled        types.Bool   `tfsdk:"latency_history_enabled"`
	Integrations                 types.List   `tfsdk:"integrations"`

	CreatedAt    types.String `tfsdk:"created_at"`
	UpdatedAt    types.String `tfsdk:"updated_at"`
	UptimeStatus types.String `tfsdk:"uptime_status"`
}

func (r *httpMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_http_monitor"
}

func (r *httpMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "An HTTP(S) uptime monitor. Kuvasz periodically requests `url` and records whether the " +
			"response satisfies the configured expectations.\n\n" +
			"All attributes can be changed in place; Kuvasz never requires the monitor to be recreated, so renaming a " +
			"monitor keeps its ID and its history. Status pages that reference the monitor follow the rename " +
			"automatically.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Numeric identifier assigned by Kuvasz. Use it with `terraform import`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Name of the monitor. Must be unique among HTTP monitors, and is the value " +
					"status pages reference as `http:<name>`.",
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"url": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "URL to check, including the `http://` or `https://` scheme.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(urlPattern, "must be an absolute http:// or https:// URL"),
				},
			},
			"sensitive_url": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "Whether the URL contains a secret (a signed URL or a token). When `true` " +
					"Kuvasz masks it in notifications, logs and metrics. Defaults to `false`.",
			},
			"uptime_check_interval": schema.Int64Attribute{
				Required:            true,
				MarkdownDescription: "How often the check runs, in seconds. Minimum `5`.",
				Validators:          []validator.Int64{int64validator.AtLeast(5)},
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether the monitor runs. A disabled monitor keeps its configuration and history. Defaults to `true`.",
			},
			"ssl_check_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether Kuvasz also validates the TLS certificate and warns before it expires. Defaults to `false`.",
			},
			"request_method": schema.StringAttribute{
				Optional: true,
				Computed: true,
				Default:  stringdefault.StaticString("GET"),
				MarkdownDescription: fmt.Sprintf("HTTP method used for the check. One of %s. Defaults to `GET`.",
					quotedList(httpMethods)),
				Validators: []validator.String{stringvalidator.OneOf(httpMethods...)},
			},
			"request_body": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Request body sent with `POST`, `PUT` and `PATCH` checks. Kuvasz currently " +
					"only accepts valid JSON here.",
			},
			"request_headers": schema.MapAttribute{
				Optional:            true,
				Computed:            true,
				ElementType:         types.StringType,
				Default:             mapdefault.StaticValue(emptyStringMap()),
				MarkdownDescription: "Extra headers sent with the request. Defaults to no extra headers.",
			},
			"expected_status_codes": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.Int64Type,
				Default:     listdefault.StaticValue(emptyInt64List()),
				MarkdownDescription: "Status codes that count as UP. When empty (the default) every `2xx` response " +
					"counts as UP. `1xx`, `2xx`, `3xx` and `4xx` codes are supported.",
				Validators: []validator.List{
					listvalidator.UniqueValues(),
					listvalidator.ValueInt64sAre(int64validator.Between(100, 499)),
				},
			},
			"expected_keyword": schema.StringAttribute{
				Optional: true,
				MarkdownDescription: "Keyword that must appear in the response body for the monitor to be UP. " +
					"Combine with `expected_keyword_negated` to require its absence instead.",
			},
			"expected_keyword_case_sensitive": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(false),
				MarkdownDescription: "Whether the `expected_keyword` match is case sensitive. Defaults to `false`.",
			},
			"expected_keyword_negated": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "When `true` the monitor is DOWN if `expected_keyword` *is* found. " +
					"Defaults to `false`.",
			},
			"expected_headers": schema.MapAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     mapdefault.StaticValue(emptyStringMap()),
				MarkdownDescription: "Headers the response must contain. Header names are matched case " +
					"insensitively, values exactly. Defaults to no expectations.",
			},
			"response_time_threshold_millis": schema.Int64Attribute{
				Optional: true,
				MarkdownDescription: "Response time in milliseconds above which the monitor is considered DOWN. " +
					"Between `1` and `30000`. Unset means no latency expectation.",
				Validators: []validator.Int64{int64validator.Between(1, 30000)},
			},
			"failure_count_threshold": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(1),
				MarkdownDescription: "Number of consecutive failed checks before the monitor is marked DOWN. Defaults to `1`.",
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"follow_redirects": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether redirects are followed. Defaults to `true`.",
			},
			"force_no_cache": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether cache busting headers are sent with the request. Defaults to `true`.",
			},
			"ssl_expiry_threshold": schema.Int64Attribute{
				Optional: true,
				Computed: true,
				Default:  int64default.StaticInt64(30),
				MarkdownDescription: "How many days before certificate expiry Kuvasz starts alerting. Only relevant " +
					"when `ssl_check_enabled` is `true`. Defaults to `30`.",
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"latency_history_enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether per-check latency is recorded for this monitor. Defaults to `true`.",
			},
			"integrations": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     listdefault.StaticValue(emptyStringList()),
				MarkdownDescription: "Notification integrations explicitly assigned to this monitor, as " +
					"`<type>:<name>` (for example `email:ops-oncall`). Integrations are configured on the Kuvasz " +
					"instance itself, not through this provider. Globally enabled integrations apply regardless of " +
					"this list. Defaults to none.",
				Validators: []validator.List{listvalidator.UniqueValues()},
			},

			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the monitor was created, as an RFC 3339 timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the monitor was last changed, as an RFC 3339 timestamp.",
			},
			"uptime_status": schema.StringAttribute{
				Computed: true,
				MarkdownDescription: "Latest observed status: `UP` or `DOWN`, or null when no check has completed " +
					"yet. This is live data and changes outside of Terraform.",
			},
		},
	}
}

func (r *httpMonitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// toWrite builds the API payload from the plan.
func (m *httpMonitorModel) toWrite(ctx context.Context, diags *diag.Diagnostics) client.HTTPMonitorWrite {
	return client.HTTPMonitorWrite{
		Name:                         m.Name.ValueString(),
		URL:                          m.URL.ValueString(),
		SensitiveURL:                 m.SensitiveURL.ValueBool(),
		UptimeCheckInterval:          int32(m.UptimeCheckInterval.ValueInt64()), //nolint:gosec // validated >= 5, ceiling is practical not technical
		Enabled:                      m.Enabled.ValueBool(),
		SSLCheckEnabled:              m.SSLCheckEnabled.ValueBool(),
		RequestMethod:                m.RequestMethod.ValueString(),
		LatencyHistoryEnabled:        m.LatencyHistoryEnabled.ValueBool(),
		ForceNoCache:                 m.ForceNoCache.ValueBool(),
		FollowRedirects:              m.FollowRedirects.ValueBool(),
		SSLExpiryThreshold:           int32(m.SSLExpiryThreshold.ValueInt64()), //nolint:gosec // validated >= 0
		FailureCountThreshold:        m.FailureCountThreshold.ValueInt64(),
		Integrations:                 stringSlice(ctx, m.Integrations, diags),
		ExpectedStatusCodes:          int32Slice(ctx, m.ExpectedStatusCodes, diags),
		ResponseTimeThresholdMillis:  int32Ptr(m.ResponseTimeThresholdMillis),
		ExpectedKeyword:              stringPtr(m.ExpectedKeyword),
		ExpectedKeywordCaseSensitive: m.ExpectedKeywordCaseSensitive.ValueBool(),
		ExpectedKeywordNegated:       m.ExpectedKeywordNegated.ValueBool(),
		RequestHeaders:               stringMap(ctx, m.RequestHeaders, diags),
		ExpectedHeaders:              stringMap(ctx, m.ExpectedHeaders, diags),
		RequestBody:                  stringPtr(m.RequestBody),
	}
}

// fromAPI overwrites the model with what Kuvasz stored. Everything the API
// echoes back wins over the plan, so that server side normalisation shows up as
// drift immediately rather than on the next plan.
func (m *httpMonitorModel) fromAPI(in *client.HTTPMonitor) {
	m.ID = formatID(in.ID)
	m.Name = types.StringValue(in.Name)
	m.URL = types.StringValue(in.URL)
	m.SensitiveURL = types.BoolValue(in.SensitiveURL)
	m.UptimeCheckInterval = types.Int64Value(int64(in.UptimeCheckInterval))
	m.Enabled = types.BoolValue(in.Enabled)
	m.SSLCheckEnabled = types.BoolValue(in.SSLCheckEnabled)
	m.RequestMethod = types.StringValue(in.RequestMethod)
	m.RequestBody = stringValue(in.RequestBody)
	m.RequestHeaders = stringMapValue(in.RequestHeaders)
	m.ExpectedStatusCodes = int64ListValue(in.ExpectedStatusCodes)
	m.ExpectedKeyword = stringValue(in.ExpectedKeyword)
	m.ExpectedKeywordCaseSensitive = types.BoolValue(in.ExpectedKeywordCaseSensitive)
	m.ExpectedKeywordNegated = types.BoolValue(in.ExpectedKeywordNegated)
	m.ExpectedHeaders = stringMapValue(in.ExpectedHeaders)
	m.ResponseTimeThresholdMillis = int64Value(in.ResponseTimeThresholdMillis)
	m.FailureCountThreshold = types.Int64Value(in.FailureCountThreshold)
	m.FollowRedirects = types.BoolValue(in.FollowRedirects)
	m.ForceNoCache = types.BoolValue(in.ForceNoCache)
	m.SSLExpiryThreshold = types.Int64Value(int64(in.SSLExpiryThreshold))
	m.LatencyHistoryEnabled = types.BoolValue(in.LatencyHistoryEnabled)
	m.Integrations = stringListValue(in.Integrations)
	m.CreatedAt = types.StringValue(in.CreatedAt)
	m.UpdatedAt = stringValue(in.UpdatedAt)
	m.UptimeStatus = stringValue(in.UptimeStatus)
}

func (r *httpMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan httpMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateHTTPMonitor(ctx, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create HTTP monitor", err)
		return
	}

	plan.fromAPI(created)
	// POST returns HttpMonitorDto, which has no uptimeStatus: no check has run
	// yet at this point, so null is the honest value.
	plan.UptimeStatus = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *httpMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state httpMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid HTTP monitor ID in state",
			fmt.Sprintf("%q is not a Kuvasz monitor ID; monitor IDs are integers.", state.ID.ValueString()))
		return
	}

	found, err := r.client.GetHTTPMonitor(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			// Deleted outside Terraform: drop it from state so the next plan
			// recreates it, rather than failing the whole run.
			resp.State.RemoveResource(ctx)
			return
		}
		addAPIError(&resp.Diagnostics, "Could not read HTTP monitor", err)
		return
	}

	state.fromAPI(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *httpMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state httpMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid HTTP monitor ID in state",
			fmt.Sprintf("%q is not a Kuvasz monitor ID; monitor IDs are integers.", state.ID.ValueString()))
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	updated, err := r.client.UpdateHTTPMonitor(ctx, id, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update HTTP monitor", err)
		return
	}

	plan.fromAPI(updated)
	// PATCH returns HttpMonitorDto, which carries no uptimeStatus; the previous
	// observation is still the best value we have.
	plan.UptimeStatus = state.UptimeStatus
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *httpMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state httpMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		// Nothing addressable to delete; treat as already gone.
		return
	}
	if err := r.client.DeleteHTTPMonitor(ctx, id); err != nil {
		addAPIError(&resp.Diagnostics, "Could not delete HTTP monitor", err)
	}
}

func (r *httpMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByIntegerID(ctx, req, resp, "kuvasz_http_monitor")
}

// quotedList renders a set of allowed values for a Markdown description.
func quotedList(values []string) string {
	out := ""
	for i, v := range values {
		if i > 0 {
			out += ", "
		}
		out += "`" + v + "`"
	}
	return out
}

// importByIntegerID is the shared ImportState implementation: every Kuvasz
// object is addressed by an integer ID, so the import ID is validated to be one
// before it lands in state.
func importByIntegerID(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse, typeName string) {
	if _, err := parseID(req.ID); err != nil {
		resp.Diagnostics.AddError(
			"Invalid import ID",
			fmt.Sprintf("%s is imported by its numeric Kuvasz ID, but %q is not an integer.\n\n"+
				"Find the ID in the Kuvasz UI URL, or with the API.\n\n"+
				"    terraform import %s.example 42", typeName, req.ID, typeName),
		)
		return
	}
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
