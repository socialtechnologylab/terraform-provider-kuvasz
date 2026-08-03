package provider

import (
	"context"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/socialtechnologylab/terraform-provider-kuvasz/internal/client"
)

// ---------------------------------------------------------------------------
// Terraform value -> Go value
// ---------------------------------------------------------------------------

// stringPtr converts an optional string attribute to the pointer the API uses
// for nullable fields. Unknown is treated as null, which only happens when a
// value is interpolated from another resource that has not been applied yet;
// the framework never hands us an unknown for a value we are about to send.
func stringPtr(v types.String) *string {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	s := v.ValueString()
	return &s
}

// int32Ptr converts an optional number attribute to a nullable int32.
func int32Ptr(v types.Int64) *int32 {
	if v.IsNull() || v.IsUnknown() {
		return nil
	}
	n := int32(v.ValueInt64()) //nolint:gosec // range is enforced by schema validators
	return &n
}

// stringSlice flattens a list of strings. A null or unknown list becomes an
// empty (non-nil) slice, because the Kuvasz API normalises null collections to
// empty ones and we want the request to mirror what will be read back.
func stringSlice(ctx context.Context, v types.List, diags *diag.Diagnostics) []string {
	out := []string{}
	if v.IsNull() || v.IsUnknown() {
		return out
	}
	diags.Append(v.ElementsAs(ctx, &out, false)...)
	if out == nil {
		out = []string{}
	}
	return out
}

// int32Slice flattens a list of numbers into int32s.
func int32Slice(ctx context.Context, v types.List, diags *diag.Diagnostics) []int32 {
	if v.IsNull() || v.IsUnknown() {
		return []int32{}
	}
	var raw []int64
	diags.Append(v.ElementsAs(ctx, &raw, false)...)
	out := make([]int32, 0, len(raw))
	for _, n := range raw {
		out = append(out, int32(n)) //nolint:gosec // range is enforced by schema validators
	}
	return out
}

// stringMap flattens a map of strings, normalising null/unknown to an empty map.
func stringMap(ctx context.Context, v types.Map, diags *diag.Diagnostics) map[string]string {
	out := map[string]string{}
	if v.IsNull() || v.IsUnknown() {
		return out
	}
	diags.Append(v.ElementsAs(ctx, &out, false)...)
	if out == nil {
		out = map[string]string{}
	}
	return out
}

// ---------------------------------------------------------------------------
// Go value -> Terraform value
// ---------------------------------------------------------------------------

func stringValue(p *string) types.String {
	if p == nil {
		return types.StringNull()
	}
	return types.StringValue(*p)
}

func int64Value(p *int32) types.Int64 {
	if p == nil {
		return types.Int64Null()
	}
	return types.Int64Value(int64(*p))
}

func stringListValue(in []string) types.List {
	elems := make([]attr.Value, 0, len(in))
	for _, s := range in {
		elems = append(elems, types.StringValue(s))
	}
	return types.ListValueMust(types.StringType, elems)
}

func int64ListValue(in []int32) types.List {
	elems := make([]attr.Value, 0, len(in))
	for _, n := range in {
		elems = append(elems, types.Int64Value(int64(n)))
	}
	return types.ListValueMust(types.Int64Type, elems)
}

func stringMapValue(in map[string]string) types.Map {
	elems := make(map[string]attr.Value, len(in))
	for k, v := range in {
		elems[k] = types.StringValue(v)
	}
	return types.MapValueMust(types.StringType, elems)
}

// emptyStringList and emptyStringMap are the schema defaults for collection
// attributes: Kuvasz stores an omitted collection as an empty one and reads it
// back that way, so defaulting to empty is what keeps plans clean.
func emptyStringList() types.List { return types.ListValueMust(types.StringType, []attr.Value{}) }
func emptyInt64List() types.List  { return types.ListValueMust(types.Int64Type, []attr.Value{}) }
func emptyStringMap() types.Map   { return types.MapValueMust(types.StringType, map[string]attr.Value{}) }

// ---------------------------------------------------------------------------
// Identifiers and diagnostics
// ---------------------------------------------------------------------------

// parseID turns the string id carried in state (and given to terraform import)
// back into the integer the API addresses resources by.
func parseID(s string) (int64, error) {
	return strconv.ParseInt(s, 10, 64)
}

func formatID(id int64) types.String {
	return types.StringValue(strconv.FormatInt(id, 10))
}

// addAPIError appends a diagnostic for err. API errors get the typed, actionable
// summary/detail pair from the client package; anything else (transport
// failures, JSON problems) is reported verbatim under fallbackSummary.
func addAPIError(diags *diag.Diagnostics, fallbackSummary string, err error) {
	if apiErr, ok := client.AsAPIError(err); ok {
		diags.AddError(apiErr.Summary(), apiErr.Detail())
		return
	}
	diags.AddError(fallbackSummary, err.Error())
}
