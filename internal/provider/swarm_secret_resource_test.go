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
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

func TestAccSwarmSecretResource_basic(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-basic", "tf-acc-secret-basic", "initial-value"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "name", "tf-acc-secret-basic"),
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "swarm", "tf-acc-swarm-secret-basic"),
					resource.TestCheckResourceAttrSet("komodo_swarm_secret.test", "id"),
				),
			},
			{
				Config:   testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-basic", "tf-acc-secret-basic", "initial-value"),
				PlanOnly: true,
			},
		},
	})
}

func TestAccSwarmSecretResource_rotate(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-rotate", "tf-acc-secret-rotate", "value-one"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "name", "tf-acc-secret-rotate"),
				),
			},
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-rotate", "tf-acc-secret-rotate", "value-two"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_swarm_secret.test", plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "name", "tf-acc-secret-rotate"),
				),
			},
		},
	})
}

func TestAccSwarmSecretResource_importState(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-import", "tf-acc-secret-import", "import-value"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("komodo_swarm_secret.test", "id"),
				),
			},
			{
				Config:                  testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-import", "tf-acc-secret-import", "import-value"),
				ResourceName:            "komodo_swarm_secret.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"data"},
			},
		},
	})
}

// After import, data is unknown to Terraform: the next apply must rotate the
// secret in place, never destroy and recreate it.
func TestAccSwarmSecretResource_importThenPlan(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-import-plan", "tf-acc-secret-import-plan", "import-value"),
			},
			// Forget the secret without deleting it, so that the next step
			// imports an unmanaged secret as a user would.
			{
				Config: testAccSwarmSecretForgetConfig(swarmServerID, "tf-acc-swarm-secret-import-plan"),
			},
			{
				Config:             testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-import-plan", "tf-acc-secret-import-plan", "import-value"),
				ImportStateId:      "tf-acc-swarm-secret-import-plan:tf-acc-secret-import-plan",
				ResourceName:       "komodo_swarm_secret.test",
				ImportState:        true,
				ImportStatePersist: true,
			},
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-import-plan", "tf-acc-secret-import-plan", "import-value"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_swarm_secret.test", plancheck.ResourceActionUpdate),
					},
				},
			},
		},
	})
}

func TestAccSwarmSecretResource_labels(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfigLabels(swarmServerID, "tf-acc-swarm-secret-labels", "tf-acc-secret-labels", `["env=test"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "labels.#", "1"),
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "labels.0", "env=test"),
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "driver", ""),
					resource.TestCheckResourceAttr("komodo_swarm_secret.test", "template_driver", ""),
				),
			},
			{
				Config: testAccSwarmSecretResourceConfigLabels(swarmServerID, "tf-acc-swarm-secret-labels", "tf-acc-secret-labels", `["env=test", "team=platform"]`),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("komodo_swarm_secret.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
				Check: resource.TestCheckResourceAttr("komodo_swarm_secret.test", "labels.#", "2"),
			},
		},
	})
}

func TestAccSwarmSecretResource_disappears(t *testing.T) {
	swarmServerID := testAccSwarmSecretPreCheck(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccSwarmSecretResourceConfig(swarmServerID, "tf-acc-swarm-secret-disappears", "tf-acc-secret-disappears", "disappear-value"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("komodo_swarm_secret.test", "id"),
					testAccSwarmSecretDisappears("komodo_swarm_secret.test"),
				),
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func testAccSwarmSecretDisappears(resourceName string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("resource not found in state: %s", resourceName)
		}
		swarm := rs.Primary.Attributes["swarm"]
		name := rs.Primary.Attributes["name"]

		c := client.NewClient(
			os.Getenv("KOMODO_ENDPOINT"),
			os.Getenv("KOMODO_USERNAME"),
			os.Getenv("KOMODO_PASSWORD"),
		)
		return c.RemoveSwarmSecrets(context.Background(), client.RemoveSwarmSecretsRequest{
			Swarm:   swarm,
			Secrets: []string{name},
		})
	}
}

// testAccSwarmSecretPreCheck returns the ID of a Komodo server that is a
// Docker Swarm manager, from KOMODO_TEST_SWARM_SERVER_ID. Swarm secrets can
// only be managed through a swarm manager, so the test is skipped without one.
func testAccSwarmSecretPreCheck(t *testing.T) string {
	t.Helper()
	id := os.Getenv("KOMODO_TEST_SWARM_SERVER_ID")
	if id == "" {
		t.Skip("skipping swarm secret acceptance test: set KOMODO_TEST_SWARM_SERVER_ID to a Komodo server that is a Docker Swarm manager")
	}
	return id
}

func testAccSwarmSecretResourceConfig(swarmServerID, swarmName, secretName, data string) string {
	return fmt.Sprintf(`
resource "komodo_swarm" "test" {
  name       = %q
  server_ids = [%q]
}

resource "komodo_swarm_secret" "test" {
  swarm = komodo_swarm.test.name
  name  = %q
  data  = %q
}
`, swarmName, swarmServerID, secretName, data)
}

// testAccSwarmSecretForgetConfig keeps the swarm and removes
// komodo_swarm_secret.test from state without deleting the secret.
func testAccSwarmSecretForgetConfig(swarmServerID, swarmName string) string {
	return fmt.Sprintf(`
resource "komodo_swarm" "test" {
  name       = %q
  server_ids = [%q]
}

removed {
  from = komodo_swarm_secret.test

  lifecycle {
    destroy = false
  }
}
`, swarmName, swarmServerID)
}

func testAccSwarmSecretResourceConfigLabels(swarmServerID, swarmName, secretName, labels string) string {
	return fmt.Sprintf(`
resource "komodo_swarm" "test" {
  name       = %q
  server_ids = [%q]
}

resource "komodo_swarm_secret" "test" {
  swarm  = komodo_swarm.test.name
  name   = %q
  data   = "labels-value"
  labels = %s
}
`, swarmName, swarmServerID, secretName, labels)
}

func wrongRawSwarmSecretPlan(t *testing.T, r *SwarmSecretResource) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	return tfsdk.Plan{
		Raw:    tftypes.NewValue(tftypes.String, "invalid"),
		Schema: schemaResp.Schema,
	}
}

func wrongRawSwarmSecretState(t *testing.T, r *SwarmSecretResource) tfsdk.State {
	t.Helper()
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	return tfsdk.State{
		Raw:    tftypes.NewValue(tftypes.String, "invalid"),
		Schema: schemaResp.Schema,
	}
}

func TestUnitSwarmSecretResource_configure(t *testing.T) {
	t.Run("wrong_type", func(t *testing.T) {
		r := &SwarmSecretResource{}
		req := fwresource.ConfigureRequest{ProviderData: "not-a-client"}
		resp := &fwresource.ConfigureResponse{}
		r.Configure(context.Background(), req, resp)
		if !resp.Diagnostics.HasError() {
			t.Fatal("expected diagnostic error for wrong ProviderData type")
		}
	})
}

func TestUnitSwarmSecretResource_createPlanGetError(t *testing.T) {
	r := &SwarmSecretResource{client: &client.Client{}}
	req := fwresource.CreateRequest{Plan: wrongRawSwarmSecretPlan(t, r)}
	resp := &fwresource.CreateResponse{}
	r.Create(context.Background(), req, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic error for malformed plan")
	}
}

func TestUnitSwarmSecretResource_readStateGetError(t *testing.T) {
	r := &SwarmSecretResource{client: &client.Client{}}
	req := fwresource.ReadRequest{State: wrongRawSwarmSecretState(t, r)}
	resp := &fwresource.ReadResponse{}
	r.Read(context.Background(), req, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic error for malformed state")
	}
}

func TestUnitSwarmSecretResource_updatePlanGetError(t *testing.T) {
	r := &SwarmSecretResource{client: &client.Client{}}
	req := fwresource.UpdateRequest{Plan: wrongRawSwarmSecretPlan(t, r)}
	resp := &fwresource.UpdateResponse{}
	r.Update(context.Background(), req, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic error for malformed plan")
	}
}

func TestUnitSwarmSecretResource_deleteStateGetError(t *testing.T) {
	r := &SwarmSecretResource{client: &client.Client{}}
	req := fwresource.DeleteRequest{State: wrongRawSwarmSecretState(t, r)}
	resp := &fwresource.DeleteResponse{}
	r.Delete(context.Background(), req, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic error for malformed state")
	}
}

func TestUnitSwarmSecretResource_importState_invalidFormat(t *testing.T) {
	r := &SwarmSecretResource{}
	req := fwresource.ImportStateRequest{ID: "no-colon-separator"}
	resp := &fwresource.ImportStateResponse{}
	r.ImportState(context.Background(), req, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected diagnostic error for invalid import ID format")
	}
}

// ─── Mock-HTTP-server unit tests ──────────────────────────────────────────────

type swarmSecretAPICall struct {
	Path   string
	Type   string
	Params map[string]interface{}
}

// swarmSecretTestServer serves every request with the given status and body
// and records the calls it receives.
func swarmSecretTestServer(t *testing.T, status int, body string) (*client.Client, func() []swarmSecretAPICall) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []swarmSecretAPICall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type   string                 `json:"type"`
			Params map[string]interface{} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		calls = append(calls, swarmSecretAPICall{Path: r.URL.Path, Type: payload.Type, Params: payload.Params})
		mu.Unlock()
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return client.NewClientWithApiKey(srv.URL, "key", "secret"), func() []swarmSecretAPICall {
		mu.Lock()
		defer mu.Unlock()
		return append([]swarmSecretAPICall(nil), calls...)
	}
}

type swarmSecretTestValues struct {
	id, swarm, name, data, driver, templateDriver tftypes.Value
	labels                                        tftypes.Value
}

func swarmSecretDefaultValues() swarmSecretTestValues {
	return swarmSecretTestValues{
		id:             tftypes.NewValue(tftypes.String, "swarm-1:db-password"),
		swarm:          tftypes.NewValue(tftypes.String, "swarm-1"),
		name:           tftypes.NewValue(tftypes.String, "db-password"),
		data:           tftypes.NewValue(tftypes.String, "value-one"),
		driver:         tftypes.NewValue(tftypes.String, ""),
		templateDriver: tftypes.NewValue(tftypes.String, ""),
		labels:         tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{}),
	}
}

func swarmSecretRaw(t *testing.T, r *SwarmSecretResource, v swarmSecretTestValues) (schema.Schema, tftypes.Value) {
	t.Helper()
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	raw := tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
		"id":              v.id,
		"swarm":           v.swarm,
		"name":            v.name,
		"data":            v.data,
		"driver":          v.driver,
		"labels":          v.labels,
		"template_driver": v.templateDriver,
	})
	return schemaResp.Schema, raw
}

func swarmSecretState(t *testing.T, r *SwarmSecretResource, v swarmSecretTestValues) tfsdk.State {
	s, raw := swarmSecretRaw(t, r, v)
	return tfsdk.State{Schema: s, Raw: raw}
}

func swarmSecretPlan(t *testing.T, r *SwarmSecretResource, v swarmSecretTestValues) tfsdk.Plan {
	s, raw := swarmSecretRaw(t, r, v)
	return tfsdk.Plan{Schema: s, Raw: raw}
}

func swarmSecretModelFromState(t *testing.T, st tfsdk.State) SwarmSecretResourceModel {
	t.Helper()
	var m SwarmSecretResourceModel
	if diags := st.Get(context.Background(), &m); diags.HasError() {
		t.Fatalf("reading state: %v", diags)
	}
	return m
}

func TestUnitSwarmSecretResource_createClientError(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"create error"`)
	r := &SwarmSecretResource{client: c}
	v := swarmSecretDefaultValues()
	v.id = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	plan := swarmSecretPlan(t, r, v)
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: plan}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error when CreateSwarmSecret fails")
	}
}

func TestUnitSwarmSecretResource_createSuccess(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `{}`)
	r := &SwarmSecretResource{client: c}
	v := swarmSecretDefaultValues()
	v.id = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	v.labels = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{
		tftypes.NewValue(tftypes.String, "env=test"),
	})
	plan := swarmSecretPlan(t, r, v)
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: plan}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}

	got := swarmSecretModelFromState(t, resp.State)
	if got.ID.ValueString() != "swarm-1:db-password" {
		t.Errorf("id = %q, want %q", got.ID.ValueString(), "swarm-1:db-password")
	}

	cs := calls()
	if len(cs) != 1 || cs[0].Path != "/execute" || cs[0].Type != "CreateSwarmSecret" {
		t.Fatalf("expected one CreateSwarmSecret execute call, got %+v", cs)
	}
	p := cs[0].Params
	if p["swarm"] != "swarm-1" || p["name"] != "db-password" || p["data"] != "value-one" {
		t.Errorf("unexpected params: %v", p)
	}
	if _, ok := p["driver"]; ok {
		t.Errorf("empty driver must be omitted, got %v", p["driver"])
	}
	if _, ok := p["template_driver"]; ok {
		t.Errorf("empty template_driver must be omitted, got %v", p["template_driver"])
	}
	labels, ok := p["labels"].([]interface{})
	if !ok || len(labels) != 1 || labels[0] != "env=test" {
		t.Errorf("labels = %v, want [env=test]", p["labels"])
	}
}

func TestUnitSwarmSecretResource_createSendsDrivers(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `{}`)
	r := &SwarmSecretResource{client: c}
	v := swarmSecretDefaultValues()
	v.id = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
	v.driver = tftypes.NewValue(tftypes.String, "vault")
	v.templateDriver = tftypes.NewValue(tftypes.String, "golang")
	plan := swarmSecretPlan(t, r, v)
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: plan}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	p := calls()[0].Params
	if p["driver"] != "vault" || p["template_driver"] != "golang" {
		t.Errorf("unexpected driver params: %v", p)
	}
}

func TestUnitSwarmSecretResource_readNotFound(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"did not find swarm"`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected diagnostic on not-found path: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected resource to be removed from state")
	}
}

func TestUnitSwarmSecretResource_readClientError(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"internal error"`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error when ListSwarmSecrets fails")
	}
}

func TestUnitSwarmSecretResource_readSecretNotInList(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `[{"name":"other-secret","in_use":false}]`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if !resp.State.Raw.IsNull() {
		t.Fatal("expected resource to be removed from state")
	}
	cs := calls()
	if len(cs) != 1 || cs[0].Path != "/read" || cs[0].Type != "ListSwarmSecrets" || cs[0].Params["swarm"] != "swarm-1" {
		t.Fatalf("expected one ListSwarmSecrets read call for swarm-1, got %+v", cs)
	}
}

func TestUnitSwarmSecretResource_readRefreshesFields(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusOK,
		`[{"id":"abc","name":"db-password","driver":"vault","templating":"golang","in_use":true}]`)
	r := &SwarmSecretResource{client: c}
	v := swarmSecretDefaultValues()
	v.labels = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, []tftypes.Value{
		tftypes.NewValue(tftypes.String, "env=test"),
	})
	state := swarmSecretState(t, r, v)
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	got := swarmSecretModelFromState(t, resp.State)
	if got.Driver.ValueString() != "vault" {
		t.Errorf("driver = %q, want vault", got.Driver.ValueString())
	}
	if got.TemplateDriver.ValueString() != "golang" {
		t.Errorf("template_driver = %q, want golang", got.TemplateDriver.ValueString())
	}
	var labels []string
	got.Labels.ElementsAs(context.Background(), &labels, false)
	if len(labels) != 1 || labels[0] != "env=test" {
		t.Errorf("labels = %v, want configured labels kept", labels)
	}
}

// After import only id, swarm and name are set. Read must fill driver,
// template_driver and labels with the schema defaults, or the next plan
// would force a replacement of the imported secret.
func TestUnitSwarmSecretResource_readAfterImportMatchesDefaults(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusOK, `[{"name":"db-password","in_use":false}]`)
	r := &SwarmSecretResource{client: c}
	v := swarmSecretDefaultValues()
	v.data = tftypes.NewValue(tftypes.String, nil)
	v.driver = tftypes.NewValue(tftypes.String, nil)
	v.templateDriver = tftypes.NewValue(tftypes.String, nil)
	v.labels = tftypes.NewValue(tftypes.List{ElementType: tftypes.String}, nil)
	state := swarmSecretState(t, r, v)
	resp := &fwresource.ReadResponse{State: state}
	r.Read(context.Background(), fwresource.ReadRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	got := swarmSecretModelFromState(t, resp.State)
	if got.Driver.IsNull() || got.Driver.ValueString() != "" {
		t.Errorf("driver = %v, want empty string", got.Driver)
	}
	if got.TemplateDriver.IsNull() || got.TemplateDriver.ValueString() != "" {
		t.Errorf("template_driver = %v, want empty string", got.TemplateDriver)
	}
	if got.Labels.IsNull() || len(got.Labels.Elements()) != 0 {
		t.Errorf("labels = %v, want empty list", got.Labels)
	}
}

func TestUnitSwarmSecretResource_updateRotatesOnDataChange(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `{}`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	pv := swarmSecretDefaultValues()
	pv.data = tftypes.NewValue(tftypes.String, "value-two")
	plan := swarmSecretPlan(t, r, pv)
	resp := &fwresource.UpdateResponse{State: state}
	r.Update(context.Background(), fwresource.UpdateRequest{Plan: plan, State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 1 || cs[0].Path != "/execute" || cs[0].Type != "RotateSwarmSecret" {
		t.Fatalf("expected one RotateSwarmSecret call, got %+v", cs)
	}
	p := cs[0].Params
	if p["swarm"] != "swarm-1" || p["secret"] != "db-password" || p["data"] != "value-two" {
		t.Errorf("unexpected rotate params: %v", p)
	}
	if got := swarmSecretModelFromState(t, resp.State); got.Data.ValueString() != "value-two" {
		t.Errorf("data in state = %q, want value-two", got.Data.ValueString())
	}
}

func TestUnitSwarmSecretResource_updateNoRotateWhenDataUnchanged(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `{}`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	plan := swarmSecretPlan(t, r, swarmSecretDefaultValues())
	resp := &fwresource.UpdateResponse{State: state}
	r.Update(context.Background(), fwresource.UpdateRequest{Plan: plan, State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if cs := calls(); len(cs) != 0 {
		t.Fatalf("expected no API calls, got %+v", cs)
	}
}

func TestUnitSwarmSecretResource_updateRotateError(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"rotate error"`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	pv := swarmSecretDefaultValues()
	pv.data = tftypes.NewValue(tftypes.String, "value-two")
	plan := swarmSecretPlan(t, r, pv)
	resp := &fwresource.UpdateResponse{State: state}
	r.Update(context.Background(), fwresource.UpdateRequest{Plan: plan, State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error when RotateSwarmSecret fails")
	}
}

func TestUnitSwarmSecretResource_deleteSuccess(t *testing.T) {
	c, calls := swarmSecretTestServer(t, http.StatusOK, `{}`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	cs := calls()
	if len(cs) != 1 || cs[0].Type != "RemoveSwarmSecrets" {
		t.Fatalf("expected one RemoveSwarmSecrets call, got %+v", cs)
	}
	secrets, ok := cs[0].Params["secrets"].([]interface{})
	if cs[0].Params["swarm"] != "swarm-1" || !ok || len(secrets) != 1 || secrets[0] != "db-password" {
		t.Errorf("unexpected remove params: %v", cs[0].Params)
	}
}

func TestUnitSwarmSecretResource_deleteNotFoundIgnored(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"did not find secret"`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("not-found on delete must be ignored, got: %v", resp.Diagnostics)
	}
}

func TestUnitSwarmSecretResource_deleteClientError(t *testing.T) {
	c, _ := swarmSecretTestServer(t, http.StatusInternalServerError, `"internal error"`)
	r := &SwarmSecretResource{client: c}
	state := swarmSecretState(t, r, swarmSecretDefaultValues())
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error when RemoveSwarmSecrets fails")
	}
}

func TestUnitSwarmSecretResource_importStateValid(t *testing.T) {
	r := &SwarmSecretResource{}
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	resp := &fwresource.ImportStateResponse{State: tfsdk.State{
		Schema: schemaResp.Schema,
		Raw:    tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), nil),
	}}
	r.ImportState(ctx, fwresource.ImportStateRequest{ID: "my-swarm:db-password"}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	for attr, want := range map[string]string{"id": "my-swarm:db-password", "swarm": "my-swarm", "name": "db-password"} {
		var got types.String
		resp.State.GetAttribute(ctx, path.Root(attr), &got)
		if got.ValueString() != want {
			t.Errorf("%s = %q, want %q", attr, got.ValueString(), want)
		}
	}
}

// Every attribute that cannot be changed through the API must force a replacement.
func TestUnitSwarmSecretResource_schemaRequiresReplace(t *testing.T) {
	r := &SwarmSecretResource{}
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(context.Background(), fwresource.SchemaRequest{}, schemaResp)

	for _, name := range []string{"swarm", "name", "driver", "template_driver", "labels"} {
		a, ok := schemaResp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("missing attribute %q", name)
		}
		var descs []string
		switch at := a.(type) {
		case schema.StringAttribute:
			for _, m := range at.PlanModifiers {
				descs = append(descs, m.Description(context.Background()))
			}
		case schema.ListAttribute:
			for _, m := range at.PlanModifiers {
				descs = append(descs, m.Description(context.Background()))
			}
		default:
			t.Fatalf("unexpected attribute type for %q: %T", name, a)
		}
		found := false
		for _, d := range descs {
			if d == swarmSecretRequiresReplaceDescription() {
				found = true
			}
		}
		if !found {
			t.Errorf("attribute %q must require replacement, plan modifiers: %v", name, descs)
		}
	}

	a, ok := schemaResp.Schema.Attributes["data"].(schema.StringAttribute)
	if !ok {
		t.Fatalf("data must be a string attribute, got %T", schemaResp.Schema.Attributes["data"])
	}
	if len(a.PlanModifiers) != 0 || !a.Sensitive {
		t.Errorf("data must be sensitive and updatable in place")
	}
}

func swarmSecretRequiresReplaceDescription() string {
	return stringplanmodifier.RequiresReplace().Description(context.Background())
}
