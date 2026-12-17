// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"encoding/json"
	"fmt"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

// newKomodoBuilderServer fakes a Komodo Core that stores one builder.
// With v23 set it behaves like Komodo 2.3+: Server builders are returned
// with server_ids only, and passkey is dropped from URL builders (2.4).
// Otherwise it behaves like Komodo 2.0–2.2 and returns server_id.
func newKomodoBuilderServer(t *testing.T, v23 bool) (*httptest.Server, func() []map[string]interface{}) {
	t.Helper()
	var (
		mu      sync.Mutex
		builder map[string]interface{}
		writes  []map[string]interface{}
	)
	store := func(name string, cfg map[string]interface{}) {
		params, _ := cfg["params"].(map[string]interface{})
		stored := map[string]interface{}{}
		switch cfg["type"] {
		case "Server":
			var ids []interface{}
			if v, ok := params["server_ids"].([]interface{}); ok {
				ids = v
			} else if v, ok := params["server_id"].(string); ok && v != "" {
				ids = []interface{}{v}
			}
			if v23 {
				stored["server_ids"] = ids
			} else {
				// Komodo 2.0–2.2 only knows server_id and ignores server_ids.
				id, _ := params["server_id"].(string)
				stored["server_id"] = id
			}
		case "Url":
			for k, v := range params {
				if k == "passkey" && v23 {
					continue
				}
				stored[k] = v
			}
		}
		builder = map[string]interface{}{
			"_id":    map[string]string{"$oid": "builder1"},
			"name":   name,
			"tags":   []string{},
			"config": map[string]interface{}{"type": cfg["type"], "params": stored},
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/login/LoginLocalUser" {
			_, _ = w.Write([]byte(`{"type":"Jwt","data":{"jwt":"mock-token"}}`))
			return
		}
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Type   string                 `json:"type"`
			Params map[string]interface{} `json:"params"`
		}
		_ = json.Unmarshal(body, &req)
		mu.Lock()
		defer mu.Unlock()
		switch req.Type {
		case "GetVersion":
			_, _ = w.Write([]byte(`{"version":"2.4.0"}`))
			return
		case "CreateBuilder":
			cfg, _ := req.Params["config"].(map[string]interface{})
			writes = append(writes, cfg)
			name, _ := req.Params["name"].(string)
			store(name, cfg)
		case "UpdateBuilder":
			cfg, _ := req.Params["config"].(map[string]interface{})
			writes = append(writes, cfg)
			name, _ := builder["name"].(string)
			store(name, cfg)
		case "DeleteBuilder":
			out, _ := json.Marshal(builder)
			builder = nil
			_, _ = w.Write(out)
			return
		case "GetBuilder":
			if builder == nil {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`"did not find builder"`))
				return
			}
		case "UpdateResourceMeta", "RenameBuilder":
		default:
			t.Errorf("unexpected request type %q", req.Type)
		}
		out, _ := json.Marshal(builder)
		_, _ = w.Write(out)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []map[string]interface{} {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]interface{}(nil), writes...)
	}
}

func builderServerConfig(srvURL, attr string) string {
	return mockBuilderProviderConfig(srvURL) + fmt.Sprintf(`
resource "komodo_builder" "test" {
  name = "tf-builder"
  type = "Server"
  server_config {
    %s
  }
}`, attr)
}

// Komodo 2.3+ returns server_ids instead of server_id. Every step also
// asserts an empty plan after apply, which fails on the old behaviour
// ("inconsistent result" or a perpetual diff).
func TestUnitBuilderResource_serverIDsKomodo23(t *testing.T) {
	srv, writes := newKomodoBuilderServer(t, true)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: builderServerConfig(srv.URL, `server_id = "srv-a"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_id", "srv-a"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.#", "1"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.0", "srv-a"),
				),
			},
			{
				Config: builderServerConfig(srv.URL, `server_ids = ["srv-a", "srv-b"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_builder.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_id", "srv-a"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.#", "2"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.1", "srv-b"),
				),
			},
			{
				Config: builderServerConfig(srv.URL, `server_id = "srv-c"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_id", "srv-c"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.#", "1"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.0", "srv-c"),
				),
			},
		},
	})

	// A single server is sent as server_id (every Komodo 2.x accepts it),
	// several as server_ids; never both, which Komodo rejects.
	var sent []string
	for _, w := range writes() {
		params, _ := w["params"].(map[string]interface{})
		_, hasID := params["server_id"]
		_, hasIDs := params["server_ids"]
		if hasID && hasIDs {
			t.Errorf("sent both server_id and server_ids: %v", params)
		}
		if hasIDs {
			sent = append(sent, "server_ids")
		} else {
			sent = append(sent, "server_id")
		}
	}
	if got := strings.Join(sent, ","); got != "server_id,server_ids,server_id" {
		t.Errorf("write sequence = %s, want server_id,server_ids,server_id", got)
	}
}

// Komodo 2.0–2.2 return server_id; a single server must keep working.
func TestUnitBuilderResource_serverIDKomodo22(t *testing.T) {
	srv, _ := newKomodoBuilderServer(t, false)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: builderServerConfig(srv.URL, `server_id = "srv-a"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_id", "srv-a"),
					resource.TestCheckResourceAttr("komodo_builder.test", "server_config.server_ids.0", "srv-a"),
				),
			},
		},
	})
}

// Komodo 2.4 removed passkey and no longer returns it.
func TestUnitBuilderResource_passkeyKomodo24(t *testing.T) {
	srv, _ := newKomodoBuilderServer(t, true)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: mockBuilderProviderConfig(srv.URL) + `
resource "komodo_builder" "test" {
  name = "tf-builder"
  type = "Url"
  url_config {
    address = "http://periphery:8120"
    passkey = "legacy-passkey"
  }
}`,
				Check: resource.TestCheckResourceAttr("komodo_builder.test", "url_config.passkey", "legacy-passkey"),
			},
		},
	})
}

func TestUnitServerBuilderConfig_fromModel(t *testing.T) {
	ctx := t.Context()
	list := func(ids ...string) ServerConfigModel {
		v, _ := typesListOfStrings(ctx, ids)
		return ServerConfigModel{ServerID: typesStringNull(), ServerIDs: v}
	}
	cases := []struct {
		name string
		in   ServerConfigModel
		want client.ServerBuilderConfig
	}{
		{"single id", ServerConfigModel{ServerID: typesString("a"), ServerIDs: typesListNull()}, client.ServerBuilderConfig{ServerID: "a"}},
		{"single entry list", list("a"), client.ServerBuilderConfig{ServerID: "a"}},
		{"several", list("a", "b"), client.ServerBuilderConfig{ServerIDs: []string{"a", "b"}}},
	}
	for _, tc := range cases {
		got := serverBuilderConfigFromModel(ctx, &tc.in)
		if got.ServerID != tc.want.ServerID || strings.Join(got.ServerIDs, ",") != strings.Join(tc.want.ServerIDs, ",") {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func typesString(s string) types.String { return types.StringValue(s) }
func typesStringNull() types.String     { return types.StringNull() }
func typesListNull() types.List         { return types.ListNull(types.StringType) }
func typesListOfStrings(ctx context.Context, ids []string) (types.List, error) {
	v, d := types.ListValueFrom(ctx, types.StringType, ids)
	if d.HasError() {
		return v, fmt.Errorf("%v", d)
	}
	return v, nil
}
