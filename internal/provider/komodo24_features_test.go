// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/action"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

// ─── Acceptance tests: Komodo 2.3 / 2.4 options ──────────────────────────────

func TestAccStackResource_komodo24Options(t *testing.T) {
	const name = "tf-acc-stack-komodo24"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccStackResourceConfig_basic(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_stack.test", "force_recreate_enabled", "false"),
					resource.TestCheckResourceAttr("komodo_stack.test", "unhealthy_alerts_enabled", "true"),
				),
			},
			{
				Config: testAccStackKomodo24Config(name, true, false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_stack.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_stack.test", "force_recreate_enabled", "true"),
					resource.TestCheckResourceAttr("komodo_stack.test", "unhealthy_alerts_enabled", "false"),
					resource.TestCheckResourceAttr("data.komodo_stack.test", "force_recreate_enabled", "true"),
					resource.TestCheckResourceAttr("data.komodo_stack.test", "unhealthy_alerts_enabled", "false"),
				),
			},
			{
				Config:   testAccStackKomodo24Config(name, true, false),
				PlanOnly: true,
			},
			// Removing the attributes restores Komodo's defaults.
			{
				Config: testAccStackResourceConfig_basic(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_stack.test", "force_recreate_enabled", "false"),
					resource.TestCheckResourceAttr("komodo_stack.test", "unhealthy_alerts_enabled", "true"),
				),
			},
			{
				ResourceName:      "komodo_stack.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccStackKomodo24Config(name string, forceRecreate, unhealthyAlerts bool) string {
	return fmt.Sprintf(`
resource "komodo_stack" "test" {
  name                     = %q
  force_recreate_enabled   = %t
  unhealthy_alerts_enabled = %t
}

data "komodo_stack" "test" {
  id = komodo_stack.test.id
}
`, name, forceRecreate, unhealthyAlerts)
}

func TestAccDeploymentResource_komodo24Options(t *testing.T) {
	const name = "tf-acc-deployment-komodo24"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccDeploymentResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_deployment.test", "custom_name", ""),
					resource.TestCheckResourceAttr("komodo_deployment.test", "unhealthy_alerts_enabled", "true"),
				),
			},
			{
				Config: testAccDeploymentKomodo24Config(name, "tf-acc-custom-container", false),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_deployment.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_deployment.test", "custom_name", "tf-acc-custom-container"),
					resource.TestCheckResourceAttr("komodo_deployment.test", "unhealthy_alerts_enabled", "false"),
					resource.TestCheckResourceAttr("data.komodo_deployment.test", "custom_name", "tf-acc-custom-container"),
					resource.TestCheckResourceAttr("data.komodo_deployment.test", "unhealthy_alerts_enabled", "false"),
				),
			},
			{
				Config:   testAccDeploymentKomodo24Config(name, "tf-acc-custom-container", false),
				PlanOnly: true,
			},
			// Removing custom_name clears it; unhealthy_alerts_enabled keeps
			// its value like the deployment's other computed booleans.
			{
				Config: testAccDeploymentResourceConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_deployment.test", "custom_name", ""),
					resource.TestCheckResourceAttr("komodo_deployment.test", "unhealthy_alerts_enabled", "false"),
				),
			},
			{
				ResourceName:      "komodo_deployment.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func testAccDeploymentKomodo24Config(name, customName string, unhealthyAlerts bool) string {
	return fmt.Sprintf(`
resource "komodo_deployment" "test" {
  name                     = %q
  custom_name              = %q
  unhealthy_alerts_enabled = %t
}

data "komodo_deployment" "test" {
  id = komodo_deployment.test.id
}
`, name, customName, unhealthyAlerts)
}

func TestAccApiKeyResource_access(t *testing.T) {
	const name = "tf-acc-api-key-access"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccApiKeyAccessConfig(name, false, `["10.0.0.0/8"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_api_key.test", "enabled", "false"),
					resource.TestCheckResourceAttr("komodo_api_key.test", "cidr_whitelist.#", "1"),
					resource.TestCheckResourceAttr("komodo_api_key.test", "cidr_whitelist.0", "10.0.0.0/8"),
					resource.TestCheckResourceAttr("data.komodo_api_key.test", "enabled", "false"),
					resource.TestCheckResourceAttr("data.komodo_api_key.test", "cidr_whitelist.0", "10.0.0.0/8"),
				),
			},
			// Enabling the key and widening its whitelist updates it in place.
			{
				Config: testAccApiKeyAccessConfig(name, true, `["10.0.0.0/8", "192.168.1.5"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_api_key.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_api_key.test", "enabled", "true"),
					resource.TestCheckResourceAttr("komodo_api_key.test", "cidr_whitelist.#", "2"),
					resource.TestCheckResourceAttr("komodo_api_key.test", "cidr_whitelist.1", "192.168.1.5"),
					resource.TestCheckResourceAttrSet("komodo_api_key.test", "secret"),
				),
			},
			{
				Config:   testAccApiKeyAccessConfig(name, true, `["10.0.0.0/8", "192.168.1.5"]`),
				PlanOnly: true,
			},
			// Without the attributes the key is enabled and accepts all addresses.
			{
				Config: testAccApiKeyResourceConfig(name),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_api_key.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_api_key.test", "enabled", "true"),
					resource.TestCheckResourceAttr("komodo_api_key.test", "cidr_whitelist.#", "0"),
				),
			},
		},
	})
}

func testAccApiKeyAccessConfig(name string, enabled bool, cidrWhitelist string) string {
	return fmt.Sprintf(`
resource "komodo_api_key" "test" {
  name           = %q
  enabled        = %t
  cidr_whitelist = %s
}

data "komodo_api_key" "test" {
  key = komodo_api_key.test.key
}
`, name, enabled, cidrWhitelist)
}

// ─── Unit tests ──────────────────────────────────────────────────────────────

func TestUnitUnhealthyAlertsFromAPI(t *testing.T) {
	yes, no := true, false
	cases := []struct {
		name  string
		api   *bool
		prior types.Bool
		want  types.Bool
	}{
		{"api true", &yes, types.BoolValue(false), types.BoolValue(true)},
		{"api false", &no, types.BoolValue(true), types.BoolValue(false)},
		{"pre-2.4 keeps prior", nil, types.BoolValue(false), types.BoolValue(false)},
		{"pre-2.4 without prior", nil, types.BoolNull(), types.BoolValue(true)},
		{"pre-2.4 unknown prior", nil, types.BoolUnknown(), types.BoolValue(true)},
	}
	for _, tc := range cases {
		if got := unhealthyAlertsFromAPI(tc.api, tc.prior); !got.Equal(tc.want) {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := optionalBoolFromAPI(nil); !got.IsNull() {
		t.Errorf("optionalBoolFromAPI(nil) = %s, want null", got)
	}
}

func TestUnitStackConfigFromModel_komodo24Options(t *testing.T) {
	data := &StackResourceModel{
		ForceRecreate:   types.BoolValue(true),
		UnhealthyAlerts: types.BoolValue(false),
	}
	cfg := stackConfigFromModel(context.Background(), &client.Client{}, data)
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"force_recreate":true`, `"send_unhealthy_alerts":false`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("stack config %s does not contain %s", raw, want)
		}
	}
}

func TestUnitPartialDeploymentConfig_komodo24Options(t *testing.T) {
	data := &DeploymentResourceModel{
		CustomName:             types.StringValue(""),
		UnhealthyAlertsEnabled: types.BoolValue(false),
	}
	cfg := partialDeploymentConfigFromModel(context.Background(), &client.Client{}, data)
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	// An empty custom_name must be sent so that removing it clears it.
	for _, want := range []string{`"custom_name":""`, `"send_unhealthy_alerts":false`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("deployment config %s does not contain %s", raw, want)
		}
	}
}

type apiKeyCall struct {
	Path   string
	Type   string
	Params map[string]interface{}
}

// apiKeyMockServer fakes the Komodo API key endpoints and records the calls
// other than ListApiKeys, which CreateApiKey uses to read the new key. The
// update response is returned for UpdateApiKey.
func apiKeyMockServer(t *testing.T, update string) (*client.Client, func() []apiKeyCall) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []apiKeyCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		call := apiKeyCall{Path: r.URL.Path}
		if typ, ok := payload["type"].(string); ok {
			call.Type = typ
			call.Params, _ = payload["params"].(map[string]interface{})
		} else {
			call.Params = payload
		}
		if call.Type != "ListApiKeys" {
			mu.Lock()
			calls = append(calls, call)
			mu.Unlock()
		}
		switch {
		case call.Type == "ListApiKeys":
			fmt.Fprint(w, `[{"key":"K-1","user_id":"u1","name":"k","created_at":1,"expires":0}]`)
		case r.URL.Path == "/auth/manage/CreateApiKey":
			fmt.Fprint(w, `{"key":"K-1","secret":"S-1","user_id":"u1","name":"k","created_at":1,"expires":0}`)
		case call.Type == "UpdateApiKey":
			fmt.Fprint(w, update)
		default:
			t.Errorf("unexpected request %s %s", r.URL.Path, call.Type)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)
	return client.NewClientWithApiKey(srv.URL, "key", "secret"), func() []apiKeyCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]apiKeyCall(nil), calls...)
	}
}

type apiKeyValues struct {
	name    string // "k" when empty
	enabled bool
	cidrs   []string
}

func apiKeyRaw(t *testing.T, r *ApiKeyResource, known bool, v apiKeyValues) (fwresource.SchemaResponse, tftypes.Value) {
	t.Helper()
	ctx := context.Background()
	schemaResp := fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, &schemaResp)
	str := func(s string) tftypes.Value {
		if !known {
			return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
		}
		return tftypes.NewValue(tftypes.String, s)
	}
	name := v.name
	if name == "" {
		name = "k"
	}
	cidrs := make([]tftypes.Value, len(v.cidrs))
	for i, c := range v.cidrs {
		cidrs[i] = tftypes.NewValue(tftypes.String, c)
	}
	return schemaResp, tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
		"id":              str("K-1"),
		"key":             str("K-1"),
		"secret":          str("S-1"),
		"name":            tftypes.NewValue(tftypes.String, name),
		"user_id":         str("u1"),
		"service_user_id": tftypes.NewValue(tftypes.String, nil),
		"created_at":      str("1970-01-01T00:00:00Z"),
		"expires_at":      tftypes.NewValue(tftypes.String, ""),
		"enabled":         tftypes.NewValue(tftypes.Bool, v.enabled),
		"cidr_whitelist":  tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, cidrs),
	})
}

func TestUnitApiKeyResource_createDisabled(t *testing.T) {
	c, calls := apiKeyMockServer(t, `{"key":"K-1","name":"k","enabled":false,"cidr_whitelist":["10.0.0.0/8"]}`)
	r := &ApiKeyResource{client: c}
	s, raw := apiKeyRaw(t, r, false, apiKeyValues{enabled: false, cidrs: []string{"10.0.0.0/8"}})
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: tfsdk.Plan{Schema: s.Schema, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 2 || cs[0].Path != "/auth/manage/CreateApiKey" || cs[1].Type != "UpdateApiKey" {
		t.Fatalf("expected CreateApiKey then UpdateApiKey, got %+v", cs)
	}
	if got := fmt.Sprint(cs[0].Params["cidr_whitelist"]); got != "[10.0.0.0/8]" {
		t.Errorf("create cidr_whitelist = %s", got)
	}
	if cs[1].Params["enabled"] != false || cs[1].Params["key"] != "K-1" {
		t.Errorf("update params = %v, want key K-1 disabled", cs[1].Params)
	}
	var got ApiKeyResourceModel
	resp.Diagnostics.Append(resp.State.Get(context.Background(), &got)...)
	if got.Enabled.ValueBool() || got.Secret.ValueString() != "S-1" {
		t.Errorf("state enabled = %s, secret = %s", got.Enabled, got.Secret)
	}
}

func TestUnitApiKeyResource_createEnabledSkipsUpdate(t *testing.T) {
	c, calls := apiKeyMockServer(t, `{}`)
	r := &ApiKeyResource{client: c}
	s, raw := apiKeyRaw(t, r, false, apiKeyValues{enabled: true})
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: tfsdk.Plan{Schema: s.Schema, Raw: raw}}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 1 {
		t.Fatalf("expected only CreateApiKey, got %+v", cs)
	}
	if _, ok := cs[0].Params["cidr_whitelist"]; ok {
		t.Errorf("an empty whitelist must be omitted for older Komodo versions, got %v", cs[0].Params)
	}
}

func TestUnitApiKeyResource_updateInPlace(t *testing.T) {
	c, calls := apiKeyMockServer(t, `{"key":"K-1","name":"k","enabled":true,"cidr_whitelist":["10.0.0.0/8","192.168.1.5"]}`)
	r := &ApiKeyResource{client: c}
	s, stateRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: false, cidrs: []string{"10.0.0.0/8"}})
	_, planRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: true, cidrs: []string{"10.0.0.0/8", "192.168.1.5"}})
	resp := &fwresource.UpdateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Update(context.Background(), fwresource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s.Schema, Raw: planRaw},
		State: tfsdk.State{Schema: s.Schema, Raw: stateRaw},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 1 || cs[0].Type != "UpdateApiKey" {
		t.Fatalf("expected one UpdateApiKey call, got %+v", cs)
	}
	p := cs[0].Params
	if p["key"] != "K-1" || p["enabled"] != true || fmt.Sprint(p["cidr_whitelist"]) != "[10.0.0.0/8 192.168.1.5]" {
		t.Errorf("update params = %v", p)
	}
	if _, ok := p["name"]; ok {
		t.Errorf("name must not be sent, got %v", p)
	}
}

func TestUnitApiKeyResource_updateOnlyChangedFields(t *testing.T) {
	c, calls := apiKeyMockServer(t, `{"key":"K-1","name":"k","enabled":true,"cidr_whitelist":[]}`)
	r := &ApiKeyResource{client: c}
	s, stateRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: true, cidrs: []string{"10.0.0.0/8"}})
	_, planRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: true})
	resp := &fwresource.UpdateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Update(context.Background(), fwresource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s.Schema, Raw: planRaw},
		State: tfsdk.State{Schema: s.Schema, Raw: stateRaw},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	p := calls()[0].Params
	if _, ok := p["enabled"]; ok {
		t.Errorf("unchanged enabled must not be sent, got %v", p)
	}
	if fmt.Sprint(p["cidr_whitelist"]) != "[]" {
		t.Errorf("clearing the whitelist must send an empty list, got %v", p)
	}
}

func TestUnitApiKeyAccessToModel_preKomodo24(t *testing.T) {
	data := &ApiKeyResourceModel{Enabled: types.BoolValue(false)}
	apiKeyAccessToModel(context.Background(), &client.ApiKey{Key: "K-1"}, data)
	if !data.Enabled.Equal(types.BoolValue(false)) {
		t.Errorf("enabled = %s, want the prior false", data.Enabled)
	}
	if data.CidrWhitelist.IsNull() || len(data.CidrWhitelist.Elements()) != 0 {
		t.Errorf("cidr_whitelist = %s, want []", data.CidrWhitelist)
	}
}

// TestAccProcedureResource_batchByTags checks that a Batch* execution that
// selects resources by tag round-trips: the jsonencode'd tags list is sent as
// a JSON array and read back without a diff, also after an import.
func TestAccProcedureResource_batchByTags(t *testing.T) {
	const name = "tf-acc-procedure-batch-tags"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccProcedureBatchByTagsConfig(name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_procedure.test", "stage.0.execution.0.type", "BatchDeployStack"),
					resource.TestCheckResourceAttr("komodo_procedure.test", "stage.0.execution.0.parameters.pattern", "*"),
					resource.TestCheckResourceAttr("komodo_procedure.test", "stage.0.execution.0.parameters.tags", `["tf-acc-batch"]`),
					resource.TestCheckResourceAttr("komodo_procedure.test", "stage.0.execution.1.type", "BatchPullStack"),
					resource.TestCheckResourceAttr("komodo_procedure.test", "stage.0.execution.1.parameters.tags", `["tf-acc-batch","tf-acc-other"]`),
				),
			},
			{
				ResourceName:            "komodo_procedure.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"webhook"},
			},
		},
	})
}

func testAccProcedureBatchByTagsConfig(name string) string {
	return fmt.Sprintf(`
resource "komodo_procedure" "test" {
  name = %q

  stage {
    name = "Batch"

    execution {
      type = "BatchDeployStack"
      parameters = {
        pattern = "*"
        tags    = jsonencode(["tf-acc-batch"])
      }
    }

    execution {
      type = "BatchPullStack"
      parameters = {
        pattern = "tf-acc-none-*"
        tags    = jsonencode(["tf-acc-batch", "tf-acc-other"])
      }
    }
  }
}
`, name)
}

func TestUnitProcedureParamsFromAPI(t *testing.T) {
	m := procedureParamsFromAPI(json.RawMessage(`{"pattern":"*","tags":["prod"],"force_recreate":null,"auto_pull":null}`))
	got := map[string]string{}
	for k, v := range m.Elements() {
		sv, ok := v.(types.String)
		if !ok {
			t.Fatalf("parameter %q is %T, want types.String", k, v)
		}
		got[k] = sv.ValueString()
	}
	want := map[string]string{"pattern": "*", "tags": `["prod"]`}
	if len(got) != len(want) || got["pattern"] != want["pattern"] || got["tags"] != want["tags"] {
		t.Fatalf("procedureParamsFromAPI = %v, want %v", got, want)
	}
	for _, raw := range []string{`{}`, `{"force_recreate":null}`, `null`, `not json`} {
		if m := procedureParamsFromAPI(json.RawMessage(raw)); !m.IsNull() {
			t.Errorf("procedureParamsFromAPI(%s) = %v, want null map", raw, m)
		}
	}
}

// stackActionConfig builds a komodo_stack action config with every attribute
// null except id, action and the given bool overrides.
func stackActionConfig(ctx context.Context, t *testing.T, act string, bools map[string]bool) action.InvokeRequest {
	t.Helper()
	schm := stackActionSchema(ctx)
	vals := map[string]tftypes.Value{}
	objType, ok := schm.Schema.Type().TerraformType(ctx).(tftypes.Object)
	if !ok {
		t.Fatalf("stack action schema type is %T, want tftypes.Object", schm.Schema.Type().TerraformType(ctx))
	}
	for name, attrType := range objType.AttributeTypes {
		vals[name] = tftypes.NewValue(attrType, nil)
	}
	vals["id"] = tftypes.NewValue(tftypes.String, "stack-id")
	vals["action"] = tftypes.NewValue(tftypes.String, act)
	for k, v := range bools {
		vals[k] = tftypes.NewValue(tftypes.Bool, v)
	}
	raw := tftypes.NewValue(schm.Schema.Type().TerraformType(ctx), vals)
	return action.InvokeRequest{Config: tfsdk.Config{Schema: schm.Schema, Raw: raw}}
}

func TestUnitStackAction_deployOverrides(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		act, request string
	}{
		{"deploy", "DeployStack"},
		{"deploy_if_changed", "DeployStackIfChanged"},
	} {
		t.Run(tc.act, func(t *testing.T) {
			c, calls := cancelMockServer(t, `{}`)
			a := &StackAction{client: c}

			// Overrides that are set are sent, unset ones are left out.
			resp := &action.InvokeResponse{}
			a.Invoke(ctx, stackActionConfig(ctx, t, tc.act, map[string]bool{
				"force_recreate_enabled": true,
				"auto_pull_enabled":      false,
			}), resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %s", resp.Diagnostics)
			}
			got := calls()
			if len(got) != 1 || got[0].Type != tc.request {
				t.Fatalf("calls = %+v, want one %s", got, tc.request)
			}
			p := got[0].Params
			if p["force_recreate"] != true || p["auto_pull"] != false {
				t.Errorf("params = %v, want force_recreate=true auto_pull=false", p)
			}
			if _, ok := p["destroy_before_deploy"]; ok {
				t.Errorf("params = %v, destroy_before_deploy should be left out", p)
			}

			// Without overrides none of the keys are sent.
			resp = &action.InvokeResponse{}
			a.Invoke(ctx, stackActionConfig(ctx, t, tc.act, nil), resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %s", resp.Diagnostics)
			}
			p = calls()[1].Params
			for _, k := range []string{"force_recreate", "auto_pull", "destroy_before_deploy"} {
				if _, ok := p[k]; ok {
					t.Errorf("params = %v, %s should be left out", p, k)
				}
			}
		})
	}
}

func TestUnitApiKeyResource_updateRename(t *testing.T) {
	c, calls := apiKeyMockServer(t, `{"key":"K-1","name":"renamed","enabled":true,"cidr_whitelist":[]}`)
	r := &ApiKeyResource{client: c}
	s, stateRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: true})
	_, planRaw := apiKeyRaw(t, r, true, apiKeyValues{name: "renamed", enabled: true})
	resp := &fwresource.UpdateResponse{State: tfsdk.State{Schema: s.Schema}}
	r.Update(context.Background(), fwresource.UpdateRequest{
		Plan:  tfsdk.Plan{Schema: s.Schema, Raw: planRaw},
		State: tfsdk.State{Schema: s.Schema, Raw: stateRaw},
	}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 1 || cs[0].Type != "UpdateApiKey" {
		t.Fatalf("expected one UpdateApiKey call, got %+v", cs)
	}
	p := cs[0].Params
	if p["key"] != "K-1" || p["name"] != "renamed" {
		t.Errorf("update params = %v, want key K-1 renamed", p)
	}
	for _, k := range []string{"enabled", "cidr_whitelist"} {
		if _, ok := p[k]; ok {
			t.Errorf("unchanged %s must not be sent, got %v", k, p)
		}
	}
}

// versionMockServer answers GetVersion with the given version, or with an
// error when version is empty.
func versionMockServer(t *testing.T, version string) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if version == "" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, `{"version":%q}`, version)
	}))
	t.Cleanup(srv.Close)
	return client.NewClientWithApiKey(srv.URL, "key", "secret")
}

func TestUnitApiKeyResource_modifyPlanRename(t *testing.T) {
	for _, tc := range []struct {
		version     string
		newName     string
		wantReplace bool
	}{
		{"2.4.0", "renamed", false},
		{"2.5.1", "renamed", false},
		{"2.3.4", "renamed", true},
		{"", "renamed", true}, // version check failed
		{"2.3.4", "k", false}, // name unchanged
	} {
		t.Run(tc.version+"/"+tc.newName, func(t *testing.T) {
			r := &ApiKeyResource{client: versionMockServer(t, tc.version)}
			s, stateRaw := apiKeyRaw(t, r, true, apiKeyValues{enabled: true})
			_, planRaw := apiKeyRaw(t, r, true, apiKeyValues{name: tc.newName, enabled: true})
			plan := tfsdk.Plan{Schema: s.Schema, Raw: planRaw}
			resp := &fwresource.ModifyPlanResponse{Plan: plan}
			r.ModifyPlan(context.Background(), fwresource.ModifyPlanRequest{
				Plan:  plan,
				State: tfsdk.State{Schema: s.Schema, Raw: stateRaw},
			}, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %v", resp.Diagnostics)
			}
			if got := len(resp.RequiresReplace) > 0; got != tc.wantReplace {
				t.Errorf("requires replace = %v (%v), want %v", got, resp.RequiresReplace, tc.wantReplace)
			}
		})
	}
}

// TestAccStackAction_deployOverrides deploys a stack through the komodo_stack
// action with all per-run overrides set, so Komodo has to accept them.
func TestAccStackAction_deployOverrides(t *testing.T) {
	const name = "tf-acc-stack-action-overrides"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
data "komodo_servers" "all" {}

resource "komodo_stack" "test" {
  name      = %q
  server_id = data.komodo_servers.all.servers[0].id

  source {
    contents = <<-EOT
      services:
        web:
          image: nginx:latest
    EOT
  }

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.komodo_stack.deploy]
    }
  }
}

action "komodo_stack" "deploy" {
  config {
    id                     = komodo_stack.test.id
    action                 = "deploy"
    force_recreate_enabled = true
    auto_pull_enabled      = false
    destroy_mode_enabled   = true
  }
}
`, name),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_stack.test", "name", name),
					// The action waits for the deploy, so the stack must be
					// idle by now.
					testAccWaitForStackIdle(name),
				),
			},
		},
	})
}

// TestAccStackAction_deployFailure checks that a deploy that Komodo accepts
// but that then fails on the server fails the action.
func TestAccStackAction_deployFailure(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
data "komodo_servers" "all" {}

resource "komodo_stack" "test" {
  name      = "tf-acc-stack-action-failure"
  server_id = data.komodo_servers.all.servers[0].id

  source {
    contents = <<-EOT
      services:
        web:
          image: registry.invalid/tf-acc/does-not-exist:latest
    EOT
  }

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.komodo_stack.deploy]
    }
  }
}

action "komodo_stack" "deploy" {
  config {
    id     = komodo_stack.test.id
    action = "deploy"
  }
}
`,
				ExpectError: regexp.MustCompile(`DeployStack\s+failed`),
			},
		},
	})
}

// TestAccApiKeyResource_renameInPlace checks that renaming a key on Komodo
// 2.4 updates it in place and keeps the key.
func TestAccApiKeyResource_renameInPlace(t *testing.T) {
	var key string
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `resource "komodo_api_key" "test" { name = "tf-acc-api-key-rename" }`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_api_key.test", "name", "tf-acc-api-key-rename"),
					func(s *terraform.State) error {
						key = s.RootModule().Resources["komodo_api_key.test"].Primary.Attributes["key"]
						return nil
					},
				),
			},
			{
				Config: `resource "komodo_api_key" "test" { name = "tf-acc-api-key-renamed" }`,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_api_key.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_api_key.test", "name", "tf-acc-api-key-renamed"),
					func(s *terraform.State) error {
						if got := s.RootModule().Resources["komodo_api_key.test"].Primary.Attributes["key"]; got != key {
							return fmt.Errorf("key changed from %s to %s, want an in-place rename", key, got)
						}
						return nil
					},
				),
			},
		},
	})
}

// testAccWaitForStackIdle checks that no operation is running on the stack.
// Komodo completes the Update just before it clears the running state, so it
// allows a few seconds for that.
func testAccWaitForStackIdle(stack string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		c := client.NewClient(os.Getenv("KOMODO_ENDPOINT"), os.Getenv("KOMODO_USERNAME"), os.Getenv("KOMODO_PASSWORD"))
		deadline := time.Now().Add(5 * time.Second)
		for {
			state, err := c.GetStackActionState(context.Background(), stack)
			if err != nil {
				return err
			}
			if !state.Busy() {
				return nil
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("stack %s still busy after the action returned: %+v", stack, *state)
			}
			time.Sleep(2 * time.Second)
		}
	}
}
