package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

var (
	_ resource.Resource                = (*statusPageResource)(nil)
	_ resource.ResourceWithConfigure   = (*statusPageResource)(nil)
	_ resource.ResourceWithImportState = (*statusPageResource)(nil)
)

// NewStatusPageResource returns the kuvasz_status_page resource.
func NewStatusPageResource() resource.Resource { return &statusPageResource{} }

type statusPageResource struct {
	client *client.Client
}

type statusPageModel struct {
	ID               types.String `tfsdk:"id"`
	Title            types.String `tfsdk:"title"`
	Slug             types.String `tfsdk:"slug"`
	Public           types.Bool   `tfsdk:"public"`
	CustomLogoURL    types.String `tfsdk:"custom_logo_url"`
	CustomFaviconURL types.String `tfsdk:"custom_favicon_url"`
	Monitors         types.List   `tfsdk:"monitors"`

	CreatedAt types.String `tfsdk:"created_at"`
	UpdatedAt types.String `tfsdk:"updated_at"`
}

func (r *statusPageResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_status_page"
}

func (r *statusPageResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "A status page: a page on the Kuvasz instance that shows the current state of a chosen " +
			"set of monitors, served at `/status-page/<slug>`.\n\n" +
			"Monitors are referenced by name rather than by ID, as `http:<name>` or `push:<name>`. Reference the " +
			"monitor resources (`kuvasz_http_monitor.example.name`) rather than writing the names as literals: that " +
			"way Terraform creates and renames monitors before the page that points at them.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Numeric identifier assigned by Kuvasz. Use it with `terraform import`.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"title": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Heading shown on the page.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"slug": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "URL segment the page is served under. Must be unique, 1-50 characters, and " +
					"contain only lowercase letters, digits, `-` and `_`.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(client.SlugPattern,
						"must be 1-50 characters of lowercase letters, digits, hyphens or underscores"),
				},
			},
			"public": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(false),
				MarkdownDescription: "Whether the page can be viewed without authenticating. Defaults to `false`, " +
					"which keeps it behind the instance's login.",
			},
			"custom_logo_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Absolute URL of a logo to show on the page. Unset means the Kuvasz default.",
			},
			"custom_favicon_url": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "Absolute URL of a favicon for the page. Kuvasz only supports PNG here.",
			},
			"monitors": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     listdefault.StaticValue(emptyStringList()),
				MarkdownDescription: "Monitors shown on the page, as `http:<name>` or `push:<name>`, in the order " +
					"they should appear. Every entry must resolve to an existing monitor: Kuvasz silently discards " +
					"references it cannot resolve, so the provider checks what was actually stored and fails the " +
					"apply if anything was dropped. Defaults to an empty page.",
				Validators: []validator.List{
					listvalidator.UniqueValues(),
					listvalidator.ValueStringsAre(
						stringvalidator.RegexMatches(client.MonitorRefPattern,
							`must be a monitor reference of the form "http:<name>", "push:<name>" or "icmp:<name>"`),
					),
				},
			},

			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the page was created, as an RFC 3339 timestamp.",
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "When the page was last changed, as an RFC 3339 timestamp.",
			},
		},
	}
}

func (r *statusPageResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = configureClient(req, resp)
}

func (m *statusPageModel) toWrite(ctx context.Context, diags *diag.Diagnostics) client.StatusPageWrite {
	return client.StatusPageWrite{
		Title:            m.Title.ValueString(),
		Slug:             m.Slug.ValueString(),
		Public:           m.Public.ValueBool(),
		CustomLogoURL:    stringPtr(m.CustomLogoURL),
		CustomFaviconURL: stringPtr(m.CustomFaviconURL),
		Monitors:         stringSlice(ctx, m.Monitors, diags),
	}
}

func (m *statusPageModel) fromAPI(in *client.StatusPage) {
	m.ID = formatID(in.ID)
	m.Title = types.StringValue(in.Title)
	m.Slug = types.StringValue(in.Slug)
	m.Public = types.BoolValue(in.Public)
	m.CustomLogoURL = stringValue(in.CustomLogoURL)
	m.CustomFaviconURL = stringValue(in.CustomFaviconURL)
	m.Monitors = stringListValue(in.Monitors)
	m.CreatedAt = types.StringValue(in.CreatedAt)
	m.UpdatedAt = stringValue(in.UpdatedAt)
}

func (r *statusPageResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateStatusPage(ctx, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not create status page", err)
		return
	}

	plan.fromAPI(created)
	// Persist state before reporting dropped references: the page does exist
	// now, and losing track of it would leave an orphan on the instance.
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	checkMonitorRefs(&resp.Diagnostics, body.Monitors, created.Monitors)
}

func (r *statusPageResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid status page ID in state",
			fmt.Sprintf("%q is not a Kuvasz status page ID; status page IDs are integers.", state.ID.ValueString()))
		return
	}

	found, err := r.client.GetStatusPage(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		addAPIError(&resp.Diagnostics, "Could not read status page", err)
		return
	}

	state.fromAPI(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *statusPageResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state statusPageModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := parseID(state.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid status page ID in state",
			fmt.Sprintf("%q is not a Kuvasz status page ID; status page IDs are integers.", state.ID.ValueString()))
		return
	}

	body := plan.toWrite(ctx, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	// `monitors` is a replace-set on PATCH: sending the field replaces the whole
	// collection, so always sending it is what makes removals work.
	updated, err := r.client.UpdateStatusPage(ctx, id, body)
	if err != nil {
		addAPIError(&resp.Diagnostics, "Could not update status page", err)
		return
	}

	plan.fromAPI(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
	checkMonitorRefs(&resp.Diagnostics, body.Monitors, updated.Monitors)
}

func (r *statusPageResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state statusPageModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	id, err := parseID(state.ID.ValueString())
	if err != nil {
		return
	}
	if err := r.client.DeleteStatusPage(ctx, id); err != nil {
		addAPIError(&resp.Diagnostics, "Could not delete status page", err)
	}
}

func (r *statusPageResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importByIntegerID(ctx, req, resp, "kuvasz_status_page")
}

// checkMonitorRefs turns Kuvasz's silent dropping of unresolvable monitor
// references into a hard error.
//
// The API answers 201/200 even when it stored fewer references than were sent,
// which would otherwise show up as a status page that is quietly missing
// components and a plan that never converges.
func checkMonitorRefs(diags *diag.Diagnostics, desired, returned []string) {
	missing := client.MissingMonitorRefs(desired, returned)
	if len(missing) == 0 {
		return
	}
	diags.AddError("Status page references unknown monitors", client.MissingMonitorRefsError(missing))
}
