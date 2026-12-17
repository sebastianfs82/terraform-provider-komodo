// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

var _ resource.Resource = &NetworkResource{}
var _ resource.ResourceWithImportState = &NetworkResource{}

func NewNetworkResource() resource.Resource {
	return &NetworkResource{}
}

type NetworkResource struct {
	client *client.Client
}

type NetworkResourceModel struct {
	ID       types.String `tfsdk:"id"`
	ServerID types.String `tfsdk:"server_id"`
	Name     types.String `tfsdk:"name"`
}

func (r *NetworkResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_network"
}

func (r *NetworkResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Creates a docker network on a Komodo-managed server via `docker network create {name}`. " +
			"Changing `server` or `name` forces a new resource. " +
			"Destroying the resource removes the network from the server with `docker network rm`, " +
			"which fails while containers are still connected to it. " +
			"Creating a network whose name is already in use on the server fails: import the existing network instead.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "The resource identifier in the form `server:name`.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"server_id": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The server ID or name on which to create the network. Changing this forces a new resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
			"name": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The name of the docker network to create. Changing this forces a new resource.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.RequiresReplace(),
				},
			},
		},
	}
}

func (r *NetworkResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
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

func (r *NetworkResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data NetworkResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	tflog.Debug(ctx, "Creating docker network", map[string]interface{}{
		"server_id": data.ServerID.ValueString(),
		"name":      data.Name.ValueString(),
	})

	// Docker allows several networks with the same name, and Read and Delete
	// identify the network by name, so refuse to create a duplicate.
	existing, err := r.client.ListDockerNetworks(ctx, data.ServerID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list docker networks, got error: %s", err))
		return
	}
	if len(networksNamed(existing, data.Name.ValueString())) > 0 {
		resp.Diagnostics.AddError(
			"Network Already Exists",
			fmt.Sprintf("A docker network named %q already exists on server %q. Import it with the ID %q instead of creating it.",
				data.Name.ValueString(), data.ServerID.ValueString(), data.ServerID.ValueString()+":"+data.Name.ValueString()),
		)
		return
	}

	err = r.client.CreateNetwork(ctx, client.CreateNetworkRequest{
		Server: data.ServerID.ValueString(),
		Name:   data.Name.ValueString(),
	})
	if err != nil {
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to create network, got error: %s", err))
		return
	}

	// CreateNetwork is dispatched asynchronously through the Komodo Periphery agent.
	// Poll until the network appears in ListDockerNetworks to avoid a race where the
	// post-apply refresh sees an empty list and removes the resource from state.
	const maxRetries = 15
	networkFound := false
	for i := 0; i < maxRetries; i++ {
		if i > 0 {
			time.Sleep(time.Second)
		}
		networks, listErr := r.client.ListDockerNetworks(ctx, data.ServerID.ValueString())
		if listErr == nil {
			for _, n := range networks {
				if n.Name != nil && *n.Name == data.Name.ValueString() {
					networkFound = true
					break
				}
			}
		}
		if networkFound {
			break
		}
	}
	if !networkFound {
		resp.Diagnostics.AddError(
			"Network Creation Timeout",
			fmt.Sprintf("Network %q was not visible on server %q after creation; it may take longer to provision", data.Name.ValueString(), data.ServerID.ValueString()),
		)
		return
	}

	data.ID = types.StringValue(data.ServerID.ValueString() + ":" + data.Name.ValueString())

	tflog.Trace(ctx, "Created docker network resource")
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NetworkResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data NetworkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.ServerID.ValueString() == "" {
		resp.State.RemoveResource(ctx)
		return
	}

	networks, err := r.client.ListDockerNetworks(ctx, data.ServerID.ValueString())
	if err != nil {
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "not found") || strings.Contains(errStr, "cannot find") || strings.Contains(errStr, "did not find") {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list docker networks, got error: %s", err))
		return
	}

	found := false
	for _, n := range networks {
		if n.Name != nil && *n.Name == data.Name.ValueString() {
			found = true
			break
		}
	}

	if !found {
		tflog.Debug(ctx, "Docker network not found, removing from state", map[string]interface{}{
			"server_id": data.ServerID.ValueString(),
			"name":      data.Name.ValueString(),
		})
		resp.State.RemoveResource(ctx)
		return
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *NetworkResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	// All attributes require replacement; this method should never be called.
}

func (r *NetworkResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data NetworkResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	serverID := data.ServerID.ValueString()
	name := data.Name.ValueString()
	if serverID == "" || name == "" {
		return
	}

	networks, err := r.client.ListDockerNetworks(ctx, serverID)
	if err != nil {
		if isNotFoundError(err) {
			return
		}
		resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to list docker networks, got error: %s", err))
		return
	}

	// Delete by ID: a name is ambiguous to docker when several networks share
	// it, e.g. duplicates left behind by provider versions before 0.13.2.
	for _, n := range networksNamed(networks, name) {
		target := name
		if n.ID != nil && *n.ID != "" {
			target = *n.ID
		}
		tflog.Debug(ctx, "Deleting docker network", map[string]interface{}{"server_id": serverID, "name": name, "id": target})
		if err := r.client.DeleteNetwork(ctx, client.DeleteNetworkRequest{Server: serverID, Name: target}); err != nil {
			resp.Diagnostics.AddError("Client Error", fmt.Sprintf("Unable to delete network %q, got error: %s", name, err))
			return
		}
	}
}

// networksNamed returns the networks in the list that have the given name.
func networksNamed(networks []client.NetworkListItem, name string) []client.NetworkListItem {
	var out []client.NetworkListItem
	for _, n := range networks {
		if n.Name != nil && *n.Name == name {
			out = append(out, n)
		}
	}
	return out
}

func isNotFoundError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") || strings.Contains(msg, "cannot find") || strings.Contains(msg, "did not find")
}

func (r *NetworkResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	// ID format: "server:name"
	parts := strings.SplitN(req.ID, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		resp.Diagnostics.AddError(
			"Invalid Import ID",
			fmt.Sprintf("Expected import id in the format 'server:name', got: %q", req.ID),
		)
		return
	}

	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("server_id"), parts[0])...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("name"), parts[1])...)
}
