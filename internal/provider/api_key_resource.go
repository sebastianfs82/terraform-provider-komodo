// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

// Ensure provider defined types fully satisfy framework interfaces.
var _ resource.Resource = &ApiKeyResource{}
var _ resource.ResourceWithImportState = &ApiKeyResource{}
var _ resource.ResourceWithValidateConfig = &ApiKeyResource{}
var _ resource.ResourceWithModifyPlan = &ApiKeyResource{}

func NewApiKeyResource() resource.Resource {
	return &ApiKeyResource{}
}

// ApiKeyResource defines the resource implementation.
type ApiKeyResource struct {
	client *client.Client
}

// ApiKeyResourceModel describes the resource data model.
type ApiKeyResourceModel struct {
	ID            types.String `tfsdk:"id"`
	Key           types.String `tfsdk:"key"`
	Secret        types.String `tfsdk:"secret"`
	Name          types.String `tfsdk:"name"`
	UserID        types.String `tfsdk:"user_id"`
	ServiceUserID types.String `tfsdk:"service_user_id"`
	CreatedAt     types.String `tfsdk:"created_at"`
	ExpiresAt     types.String `tfsdk:"expires_at"`
	Enabled       types.Bool   `tfsdk:"enabled"`
	CidrWhitelist types.List   `tfsdk:"cidr_whitelist"`
}

func (r *ApiKeyResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_api_key"
}

func (r *ApiKeyResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Komodo API key.",

		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Same as `key`. Included so Terraform's import verify can compare resources.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"key": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The API key identifier.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"secret": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "The API key secret (only available on creation).",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				Required: true,
				MarkdownDescription: "A human-friendly name for the API key. On Komodo 2.4 or later, changing it renames the key in place; " +
					"on older versions, the key is replaced, which creates a new key and secret.",
			},
			"user_id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The ID of the user who owns this key.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"service_user_id": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "When set, creates the API key for the specified service user instead of the authenticated user.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"created_at": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Creation timestamp in RFC3339 format.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"expires_at": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				MarkdownDescription: "Expiration time in RFC3339 format (e.g. `2030-01-01T00:00:00Z`). Use `\"\"` (empty string) for no expiration.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"enabled": schema.BoolAttribute{
				Optional: true,
				Computed: true,
				Default:  booldefault.StaticBool(true),
				MarkdownDescription: "Whether the API key authenticates requests. A disabled key keeps its secret and is refused like an " +
					"unknown key until it is enabled again. Changing it updates the key in place. Requires Komodo 2.4 or later. " +
					"When the provider logs in with a username and password, Komodo only accepts enabling a key within " +
					"`reauthentication_window_seconds` of the login, which a Terraform run normally is.",
			},
			"cidr_whitelist": schema.ListAttribute{
				Optional:    true,
				Computed:    true,
				ElementType: types.StringType,
				Default:     listdefault.StaticValue(types.ListValueMust(types.StringType, []attr.Value{})),
				MarkdownDescription: "CIDR ranges (e.g. `10.0.0.0/8`) or IP addresses that requests using the key are accepted from. " +
					"Empty (the default) accepts all addresses. Changing it updates the key in place. Requires Komodo 2.4 or later.",
			},
		},
	}
}

func (r *ApiKeyResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var data ApiKeyResourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if data.ExpiresAt.IsNull() || data.ExpiresAt.IsUnknown() || data.ExpiresAt.ValueString() == "" {
		return
	}
	t, err := time.Parse(time.RFC3339, data.ExpiresAt.ValueString())
	if err != nil {
		resp.Diagnostics.AddAttributeError(
			path.Root("expires_at"),
			"Invalid RFC3339 Timestamp",
			fmt.Sprintf(`"expires_at" must be a valid RFC3339 timestamp (e.g. "2030-01-01T00:00:00Z") or "" for no expiration. Got: %q.`, data.ExpiresAt.ValueString()),
		)
		return
	}
	if !t.After(time.Now()) {
		resp.Diagnostics.AddAttributeError(
			path.Root("expires_at"),
			"Invalid Expiration Timestamp",
			fmt.Sprintf(`"expires_at" must be a future timestamp or "" for no expiration. Got %q, which is already in the past.`, data.ExpiresAt.ValueString()),
		)
	}
}

func (r *ApiKeyResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected *client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = c
}

func (r *ApiKeyResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating API key", map[string]interface{}{"name": data.Name.ValueString()})

	var key *client.ApiKey
	var err error

	expiresMs, err := rfc3339ToMs(data.ExpiresAt.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid expires_at value", err.Error())
		return
	}

	cidrWhitelist := make([]string, 0)
	resp.Diagnostics.Append(data.CidrWhitelist.ElementsAs(ctx, &cidrWhitelist, false)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if !data.ServiceUserID.IsNull() && !data.ServiceUserID.IsUnknown() && data.ServiceUserID.ValueString() != "" {
		key, err = r.client.CreateApiKeyForServiceUser(ctx, client.CreateApiKeyForServiceUserRequest{
			UserID:        data.ServiceUserID.ValueString(),
			Name:          data.Name.ValueString(),
			Expires:       expiresMs,
			CidrWhitelist: cidrWhitelist,
		})
	} else {
		key, err = r.client.CreateApiKey(ctx, client.CreateApiKeyRequest{
			Name:          data.Name.ValueString(),
			Expires:       expiresMs,
			CidrWhitelist: cidrWhitelist,
		})
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create API key, got error: %s", err))
		return
	}

	data.Key = types.StringValue(key.Key)
	data.ID = types.StringValue(key.Key)
	data.Secret = types.StringValue(key.Secret)
	data.UserID = types.StringValue(key.UserID)
	data.Name = types.StringValue(key.Name)
	data.CreatedAt = types.StringValue(msToRFC3339(key.CreatedAt))
	data.ExpiresAt = types.StringValue(msToRFC3339(key.Expires))

	// Komodo creates keys enabled: disable it afterwards if asked to.
	if !data.Enabled.ValueBool() {
		disabled := false
		if _, err := r.client.UpdateApiKey(ctx, client.UpdateApiKeyRequest{Key: key.Key, Enabled: &disabled}); err != nil {
			// Keep the key in state so that it is not left behind.
			data.Enabled = types.BoolValue(true)
			resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Created API key %q but unable to disable it, got error: %s", key.Key, err))
			return
		}
	}

	tflog.Trace(ctx, "Created API key resource")

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApiKeyResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	keyID := data.Key.ValueString()
	if keyID == "" {
		keyID = data.ID.ValueString()
	}
	var key *client.ApiKey
	var err error

	if !data.ServiceUserID.IsNull() && !data.ServiceUserID.IsUnknown() && data.ServiceUserID.ValueString() != "" {
		key, err = r.client.GetApiKeyForServiceUser(ctx, data.ServiceUserID.ValueString(), keyID)
	} else {
		key, err = r.client.GetApiKey(ctx, keyID)
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to read API key, got error: %s", err))
		return
	}

	if key == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	data.Key = types.StringValue(key.Key)
	data.ID = types.StringValue(key.Key)
	data.UserID = types.StringValue(key.UserID)
	data.Name = types.StringValue(key.Name)
	data.CreatedAt = types.StringValue(msToRFC3339(key.CreatedAt))
	data.ExpiresAt = types.StringValue(msToRFC3339(key.Expires))
	apiKeyAccessToModel(ctx, key, &data)
	// Secret is only returned on creation; preserve the existing state value.

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *ApiKeyResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// name, enabled and cidr_whitelist change in place; every other
	// configurable attribute requires replacement. ModifyPlan only lets a
	// name change through to here on Komodo 2.4 or later.
	var plan, state ApiKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	update := client.UpdateApiKeyRequest{Key: state.Key.ValueString()}
	changed := false
	if !plan.Name.Equal(state.Name) {
		v := plan.Name.ValueString()
		update.Name = &v
		changed = true
	}
	if !plan.Enabled.Equal(state.Enabled) {
		v := plan.Enabled.ValueBool()
		update.Enabled = &v
		changed = true
	}
	if !plan.CidrWhitelist.Equal(state.CidrWhitelist) {
		whitelist := make([]string, 0)
		resp.Diagnostics.Append(plan.CidrWhitelist.ElementsAs(ctx, &whitelist, false)...)
		if resp.Diagnostics.HasError() {
			return
		}
		update.CidrWhitelist = &whitelist
		changed = true
	}

	if changed {
		tflog.Debug(ctx, "Updating API key", map[string]interface{}{"key": update.Key})
		key, err := r.client.UpdateApiKey(ctx, update)
		if err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to update API key, got error: %s", err))
			return
		}
		apiKeyAccessToModel(ctx, key, &plan)
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

// ModifyPlan replaces the key when its name changes on Komodo before 2.4,
// which cannot rename keys. When the version cannot be read, it replaces the
// key too, so the apply does not fail half-way.
func (r *ApiKeyResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() || r.client == nil {
		return
	}
	var plan, state ApiKeyResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.Name.IsUnknown() || plan.Name.Equal(state.Name) {
		return
	}
	version, err := r.client.GetVersion(ctx)
	if err == nil && versionAtLeast(version.Version, 2, 4, 0) {
		return
	}
	tflog.Debug(ctx, "Komodo cannot rename API keys before 2.4; replacing the key", map[string]interface{}{"key": state.Key.ValueString()})
	resp.RequiresReplace = append(resp.RequiresReplace, path.Root("name"))
}

// apiKeyAccessToModel sets enabled and cidr_whitelist from Komodo's response.
// Komodo before 2.4 does not return enabled: keep the prior value.
func apiKeyAccessToModel(ctx context.Context, key *client.ApiKey, data *ApiKeyResourceModel) {
	if key.Enabled != nil {
		data.Enabled = types.BoolValue(*key.Enabled)
	} else if data.Enabled.IsNull() || data.Enabled.IsUnknown() {
		data.Enabled = types.BoolValue(true)
	}
	whitelist := key.CidrWhitelist
	if whitelist == nil {
		whitelist = []string{}
	}
	data.CidrWhitelist, _ = types.ListValueFrom(ctx, types.StringType, whitelist)
}

func (r *ApiKeyResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data ApiKeyResourceModel

	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)

	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Deleting API key", map[string]interface{}{"key": data.Key.ValueString()})

	var err error
	if !data.ServiceUserID.IsNull() && !data.ServiceUserID.IsUnknown() && data.ServiceUserID.ValueString() != "" {
		err = r.client.DeleteApiKeyForServiceUser(ctx, client.DeleteApiKeyForServiceUserRequest{
			Key: data.Key.ValueString(),
		})
	} else {
		err = r.client.DeleteApiKey(ctx, client.DeleteApiKeyRequest{
			Key: data.Key.ValueString(),
		})
	}
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete API key, got error: %s", err))
		return
	}

	tflog.Trace(ctx, "Deleted API key resource")
}

func (r *ApiKeyResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
