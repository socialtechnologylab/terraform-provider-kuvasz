package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64default"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

var (
	_ resource.Resource                = (*pushMonitorResource)(nil)
	_ resource.ResourceWithConfigure   = (*pushMonitorResource)(nil)
	_ resource.ResourceWithImportState = (*pushMonitorResource)(nil)
	_ resource.ResourceWithModifyPlan  = (*pushMonitorResource)(nil)
)

// NewPushMonitorResource returns the kuvasz_push_monitor resource.
func NewPushMonitorResource() resource.Resource { return &pushMonitorResource{} }

type pushMonitorResource struct {
	client *client.Client
}

type pushMonitorModel struct {
	ID                    types.String `tfsdk:"id"`
	Name                  types.String `tfsdk:"name"`
	HeartbeatInterval     types.Int64  `tfsdk:"heartbeat_interval"`
	GracePeriod           types.Int64  `tfsdk:"grace_period"`
	ClientSecret          types.String `tfsdk:"client_secret"`
	Enabled               types.Bool   `tfsdk:"enabled"`
	FailureCountThreshold types.Int64  `tfsdk:"failure_count_threshold"`
	Integrations          types.List   `tfsdk:"integrations"`

	PingURL      types.String `tfsdk:"ping_url"`
	CreatedAt    types.String `tfsdk:"created_at"`
	UpdatedAt    types.String `tfsdk:"updated_at"`
	UptimeStatus types.String `tfsdk:"uptime_status"`
}

func (r *pushMonitorResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_push_monitor"
}

func (r *pushMonitorResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A push (heartbeat) monitor, also known as a dead man's switch. Instead of Kuvasz " +
			"calling your service, your job calls Kuvasz: it sends a request to `ping_url` on every successful run, " +
			"and Kuvasz raises an incident when a heartbeat does not arrive in time.\n\n" +
			"All attributes can be changed in place, including `client_secret`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Numeric identifier assigned by Kuvasz. Use it with `terraform import`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "Name of the monitor. Must be unique among push monitors, and is the value " +
					"status pages reference as `push:<name>`.",
				Validators: []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"heartbeat_interval": schema.Int64Attribute{
				Required: true,
				MarkdownDescription: "How often a heartbeat is expected, in seconds. Minimum `10`. Set this to the " +
					"period of the job you are watching, for example `86400` for a nightly backup.",
				Validators: []validator.Int64{int64validator.AtLeast(10)},
			},
			"grace_period": schema.Int64Attribute{
				Required: true,
				MarkdownDescription: "Extra seconds allowed after `heartbeat_interval` before a missing heartbeat " +
					"counts as a failure. Use it to absorb normal jitter in the job's runtime.",
				Validators: []validator.Int64{int64validator.AtLeast(0)},
			},
			"client_secret": schema.StringAttribute{
				Required:  true,
				Sensitive: true,
				MarkdownDescription: fmt.Sprintf(
					"Secret that authenticates heartbeats; it forms the last path segment of `ping_url`. "+
						"Kuvasz requires at least %d characters — a UUID is a good fit. Treat it like a password: "+
						"anyone holding it can report the job as healthy.",
					client.MinClientSecretLength),
				Validators: []validator.String{stringvalidator.LengthAtLeast(client.MinClientSecretLength)},
			},
			"enabled": schema.BoolAttribute{
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
				MarkdownDescription: "Whether the monitor is active. Defaults to `true`.",
			},
			"failure_count_threshold": schema.Int64Attribute{
				Optional:            true,
				Computed:            true,
				Default:             int64default.StaticInt64(1),
				MarkdownDescription: "Number of consecutive missed heartbeats before the monitor is marked DOWN. Defaults to `1`.",
				Validators:          []validator.Int64{int64validator.AtLeast(1)},
			},
			"integrations": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     listdefault.StaticValue(emptyStringList()),
				MarkdownDescription: "Notification integrations explicitly assigned to this monitor, as " +
					"`<type>:<name>` (for example `email:ops-oncall`). Defaults to none.",
				Validators: []validator.List{listvalidator.UniqueValues()},
			},

			"ping_url": schema.StringAttribute{
				Computed:  true,
				Sensitive: true,
				MarkdownDescription: "URL your job should call to record a heartbeat, built from the provider " +
					"`endpoint` and `client_secret`. Kuvasz does not return this URL, the provider derives it.\n\n" +
					"It is marked sensitive because it embeds `client_secret`; read it with " +
					"`terraform output -raw` and store it wherever the job keeps its configuration. " +
					"A `POST` (or `GET`) records success; appending `/failure` reports a failed run.",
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
				MarkdownDescription: "Latest observed status: `UP` or `DOWN`, or null when no heartbeat has been " +
					"received yet. This is live data and changes outside of Terraform.",
			},
		},
	}
}

func (r *pushMonitorResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

// ModifyPlan fills in ping_url during planning.
//
// The heartbeat URL is a pure function of the provider endpoint and
// client_secret, both of which are normally known at plan time, so there is no
// reason to show it as "(known after apply)" and no reason for it to look like
// it is changing when it is not.
func (r *pushMonitorResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() || r.client == nil {
		// Destroy plan, or the provider is not configured yet.
		return
	}

	var plan pushMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.ClientSecret.IsUnknown() || plan.ClientSecret.IsNull() {
		return
	}

	plan.PingURL = types.StringValue(r.client.PingURL(plan.ClientSecret.ValueString()))
	resp.Diagnostics.Append(resp.Plan.Set(ctx, &plan)...)
}

func (m *pushMonitorModel) toWrite(ctx context.Context, diags *diag.Diagnostics) client.PushMonitorWrite {
	return client.PushMonitorWrite{
		Name:                  m.Name.ValueString(),
		HeartbeatInterval:     m.HeartbeatInterval.ValueInt64(),
		GracePeriod:           m.GracePeriod.ValueInt64(),
		ClientSecret:          m.ClientSecret.ValueString(),
		Enabled:               m.Enabled.ValueBool(),
		FailureCountThreshold: m.FailureCountThreshold.ValueInt64(),
		Integrations:          stringSlice(ctx, m.Integrations, diags),
	}
}

func (m *pushMonitorModel) fromAPI(in *client.PushMonitor, c *client.Client) {
	m.ID = formatID(in.ID)
	m.Name = types.StringValue(in.Name)
	m.HeartbeatInterval = types.Int64Value(in.HeartbeatInterval)
	m.GracePeriod = types.Int64Value(in.GracePeriod)
	m.ClientSecret = types.StringValue(in.ClientSecret)
	m.Enabled = types.BoolValue(in.Enabled)
	m.FailureCountThreshold = types.Int64Value(in.FailureCountThreshold)
	m.Integrations = stringListValue(in.Integrations)
	m.PingURL = types.StringValue(c.PingURL(in.ClientSecret))
	m.CreatedAt = types.StringValue(in.CreatedAt)
	m.UpdatedAt = stringValue(in.UpdatedAt)
	m.UptimeStatus = stringValue(in.UptimeStatus)
}

func (r *pushMonitorResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan pushMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreatePushMonitor(ctx, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create push monitor", err)
		return
	}

	plan.fromAPI(created, r.client)
	plan.UptimeStatus = types.StringNull()
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pushMonitorResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state pushMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid push monitor ID in state",
			fmt.Sprintf("%q is not a Kuvasz monitor ID; monitor IDs are integers.", state.ID.ValueString()))
		return
	}

	found, err := r.client.GetPushMonitor(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		addAPIError(&resp.Diagnostics, "Could not read push monitor", err)
		return
	}

	state.fromAPI(found, r.client)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *pushMonitorResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state pushMonitorModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid push monitor ID in state",
			fmt.Sprintf("%q is not a Kuvasz monitor ID; monitor IDs are integers.", state.ID.ValueString()))
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	updated, err := r.client.UpdatePushMonitor(ctx, id, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update push monitor", err)
		return
	}

	plan.fromAPI(updated, r.client)
	plan.UptimeStatus = state.UptimeStatus
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *pushMonitorResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state pushMonitorModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := parseID(state.ID.ValueString())
	if err != nil {
		return
	}
	if err := r.client.DeletePushMonitor(ctx, id); err != nil {
		addAPIError(&resp.Diagnostics, "Could not delete push monitor", err)
	}
}

func (r *pushMonitorResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByIntegerID(ctx, req, resp, "kuvasz_push_monitor")
}
