// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	fwresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

type networkCall struct {
	Type string
	Name string
}

// networkLifecycleServer fakes Komodo with the given docker networks on one
// server. CreateNetwork and DeleteNetwork answer with the given update.
func networkLifecycleServer(t *testing.T, networks string, update string) (*client.Client, func() []networkCall) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []networkCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type   string `json:"type"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		calls = append(calls, networkCall{Type: payload.Type, Name: payload.Params.Name})
		mu.Unlock()
		switch payload.Type {
		case "ListDockerNetworks":
			fmt.Fprint(w, networks)
		case "CreateNetwork", "DeleteNetwork":
			fmt.Fprint(w, update)
		default:
			t.Errorf("unexpected request %s", payload.Type)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	t.Cleanup(srv.Close)
	return client.NewClientWithApiKey(srv.URL, "key", "secret"), func() []networkCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]networkCall(nil), calls...)
	}
}

func networkCallList(calls []networkCall) string {
	parts := make([]string, len(calls))
	for i, c := range calls {
		parts[i] = c.Type
		if c.Name != "" {
			parts[i] += "(" + c.Name + ")"
		}
	}
	return strings.Join(parts, ",")
}

func networkPlan(t *testing.T, r *NetworkResource) tfsdk.Plan {
	t.Helper()
	ctx := context.Background()
	schemaResp := &fwresource.SchemaResponse{}
	r.Schema(ctx, fwresource.SchemaRequest{}, schemaResp)
	return tfsdk.Plan{Schema: schemaResp.Schema, Raw: tftypes.NewValue(schemaResp.Schema.Type().TerraformType(ctx), map[string]tftypes.Value{
		"id":        tftypes.NewValue(tftypes.String, tftypes.UnknownValue),
		"server_id": tftypes.NewValue(tftypes.String, "server-1"),
		"name":      tftypes.NewValue(tftypes.String, "test-net"),
	})}
}

const networkUpdateOK = `{"operation":"X","status":"Complete","success":true}`

func TestUnitNetworkResource_createRefusesExistingName(t *testing.T) {
	c, calls := networkLifecycleServer(t, `[{"name":"bridge","id":"b"},{"name":"test-net","id":"n1"}]`, networkUpdateOK)
	r := &NetworkResource{client: c}
	plan := networkPlan(t, r)
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: plan}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "server-1:test-net") {
		t.Fatalf("expected an already-exists error naming the import ID, got %v", resp.Diagnostics)
	}
	if got := networkCallList(calls()); got != "ListDockerNetworks" {
		t.Errorf("calls = %s, want no CreateNetwork", got)
	}
}

func TestUnitNetworkResource_createFailedUpdate(t *testing.T) {
	c, _ := networkLifecycleServer(t, `[]`, `{"operation":"CreateNetwork","status":"Complete","success":false,
	 "logs":[{"stage":"Create Network","success":false,"stderr":"could not find an available, non-overlapping IPv4 address pool"}]}`)
	r := &NetworkResource{client: c}
	plan := networkPlan(t, r)
	resp := &fwresource.CreateResponse{State: tfsdk.State{Schema: plan.Schema}}
	r.Create(context.Background(), fwresource.CreateRequest{Plan: plan}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "address pool") {
		t.Fatalf("expected the failed update to be reported, got %v", resp.Diagnostics)
	}
}

func TestUnitNetworkResource_deleteRemovesNetworkByID(t *testing.T) {
	c, calls := networkLifecycleServer(t, `[{"name":"other","id":"o1"},{"name":"test-net","id":"n1"},{"name":"test-net","id":"n2"}]`, networkUpdateOK)
	r := &NetworkResource{client: c}
	state := networkReadState(t, r, "server-1")
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if got := networkCallList(calls()); got != "ListDockerNetworks,DeleteNetwork(n1),DeleteNetwork(n2)" {
		t.Errorf("calls = %s", got)
	}
}

func TestUnitNetworkResource_deleteAlreadyGone(t *testing.T) {
	c, calls := networkLifecycleServer(t, `[{"name":"bridge","id":"b"}]`, networkUpdateOK)
	r := &NetworkResource{client: c}
	state := networkReadState(t, r, "server-1")
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected error: %v", resp.Diagnostics)
	}
	if got := networkCallList(calls()); got != "ListDockerNetworks" {
		t.Errorf("calls = %s", got)
	}
}

func TestUnitNetworkResource_deleteFailureReported(t *testing.T) {
	c, _ := networkLifecycleServer(t, `[{"name":"test-net","id":"n1"}]`, `{"operation":"DeleteNetwork","status":"Complete","success":false,
	 "logs":[{"stage":"Delete Network","success":false,"stderr":"error while removing network: network test-net has active endpoints"}]}`)
	r := &NetworkResource{client: c}
	state := networkReadState(t, r, "server-1")
	resp := &fwresource.DeleteResponse{State: state}
	r.Delete(context.Background(), fwresource.DeleteRequest{State: state}, resp)
	if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "active endpoints") {
		t.Fatalf("expected delete failure, got %v", resp.Diagnostics)
	}
}
