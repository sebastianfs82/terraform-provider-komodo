// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"errors"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

func komodoProviderConfig(t *testing.T, p *KomodoProvider, values map[string]tftypes.Value) tfsdk.Config {
	t.Helper()
	ctx := context.Background()
	schemaResp := &provider.SchemaResponse{}
	p.Schema(ctx, provider.SchemaRequest{}, schemaResp)
	all := map[string]tftypes.Value{}
	for name := range schemaResp.Schema.Attributes {
		all[name] = tftypes.NewValue(tftypes.String, nil)
	}
	for k, v := range values {
		all[k] = v
	}
	return tfsdk.Config{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), all),
	}
}

// Issue #12: when the endpoint or credentials depend on resources that are
// not created yet, plan must not fail in Configure.
func TestUnitProvider_configureUnknownValuesDefers(t *testing.T) {
	t.Setenv("KOMODO_ENDPOINT", "")
	t.Setenv("KOMODO_USERNAME", "")
	t.Setenv("KOMODO_PASSWORD", "")
	t.Setenv("KOMODO_API_KEY", "")
	t.Setenv("KOMODO_API_SECRET", "")

	for _, attr := range []string{"endpoint", "username", "password", "api_key", "api_secret"} {
		t.Run(attr, func(t *testing.T) {
			p := &KomodoProvider{version: "test"}
			cfg := komodoProviderConfig(t, p, map[string]tftypes.Value{
				attr: tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
			})
			resp := &provider.ConfigureResponse{}
			p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error with unknown %s: %v", attr, resp.Diagnostics)
			}
			if resp.ResourceData != nil || resp.DataSourceData != nil {
				t.Fatal("expected no client while configuration is unknown")
			}
		})
	}
}

func TestUnitProvider_configureMissingEndpointStillFails(t *testing.T) {
	t.Setenv("KOMODO_ENDPOINT", "")
	t.Setenv("KOMODO_API_KEY", "")
	t.Setenv("KOMODO_API_SECRET", "")
	p := &KomodoProvider{version: "test"}
	cfg := komodoProviderConfig(t, p, map[string]tftypes.Value{
		"username": tftypes.NewValue(tftypes.String, "admin"),
		"password": tftypes.NewValue(tftypes.String, "secret"),
	})
	resp := &provider.ConfigureResponse{}
	p.Configure(context.Background(), provider.ConfigureRequest{Config: cfg}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected an error for a known but empty endpoint")
	}
}

// Resources and data sources keep a nil client while the provider is not
// configured. Calls must return a clear error instead of panicking.
func TestUnitClient_nilClientReturnsNotConfigured(t *testing.T) {
	var c *client.Client
	if _, err := c.GetVersion(context.Background()); !errors.Is(err, client.ErrNotConfigured) {
		t.Fatalf("GetVersion on nil client: err = %v, want ErrNotConfigured", err)
	}
	if _, err := c.ListStacks(context.Background()); !errors.Is(err, client.ErrNotConfigured) {
		t.Fatalf("ListStacks on nil client: err = %v, want ErrNotConfigured", err)
	}
	if c.Endpoint() != "" {
		t.Fatal("Endpoint on nil client should be empty")
	}
}
