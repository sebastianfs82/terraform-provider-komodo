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

	"github.com/hashicorp/terraform-plugin-framework/action"

	"github.com/sebastianfs82/terraform-provider-komodo/internal/client"
)

type cancelCall struct {
	Path   string
	Type   string
	Params map[string]interface{}
}

// cancelMockServer records the requests it receives and answers each with
// the given body.
func cancelMockServer(t *testing.T, body string) (*client.Client, func() []cancelCall) {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []cancelCall
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type   string                 `json:"type"`
			Params map[string]interface{} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		calls = append(calls, cancelCall{Path: r.URL.Path, Type: payload.Type, Params: payload.Params})
		mu.Unlock()
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return client.NewClientWithApiKey(srv.URL, "key", "secret"), func() []cancelCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]cancelCall(nil), calls...)
	}
}

type cancelCase struct {
	name      string
	operation string // action attribute value
	request   string // Komodo execute request type
	param     string // param holding the target
	target    string
	invoke    func(ctx context.Context, c *client.Client, op string) *action.InvokeResponse
}

func simpleActionInvoker(newAction func(*client.Client) action.Action, target string) func(context.Context, *client.Client, string) *action.InvokeResponse {
	return func(ctx context.Context, c *client.Client, op string) *action.InvokeResponse {
		a := newAction(c)
		schemaResp := &action.SchemaResponse{}
		a.Schema(ctx, action.SchemaRequest{}, schemaResp)
		resp := &action.InvokeResponse{}
		a.Invoke(ctx, buildSimpleActionInvokeReq(ctx, schemaResp.Schema, target, op), resp)
		return resp
	}
}

func cancelCases() []cancelCase {
	return []cancelCase{
		{
			name: "build", operation: "cancel", request: "CancelBuild", param: "build", target: "build-id",
			invoke: simpleActionInvoker(func(c *client.Client) action.Action { return &BuildAction{client: c} }, "build-id"),
		},
		{
			name: "repo", operation: "cancel_build", request: "CancelRepoBuild", param: "repo", target: "repo-id",
			invoke: simpleActionInvoker(func(c *client.Client) action.Action { return &RepoAction{client: c} }, "repo-id"),
		},
		{
			name: "action", operation: "cancel", request: "CancelAction", param: "action", target: "action-id",
			invoke: simpleActionInvoker(func(c *client.Client) action.Action { return &KomodoActionAction{client: c} }, "action-id"),
		},
		{
			name: "procedure", operation: "cancel", request: "CancelProcedure", param: "procedure", target: "proc-id",
			invoke: simpleActionInvoker(func(c *client.Client) action.Action { return &ProcedureAction{client: c} }, "proc-id"),
		},
		{
			name: "deployment", operation: "cancel", request: "CancelDeploy", param: "deployment", target: "dep-cancel",
			invoke: func(ctx context.Context, c *client.Client, op string) *action.InvokeResponse {
				a := &DeploymentAction{client: c}
				schemaResp := &action.SchemaResponse{}
				a.Schema(ctx, action.SchemaRequest{}, schemaResp)
				resp := &action.InvokeResponse{}
				a.Invoke(ctx, buildDeploymentActionInvokeReq(ctx, *schemaResp, "dep-cancel", op), resp)
				return resp
			},
		},
		{
			name: "stack", operation: "cancel", request: "CancelStackDeploy", param: "stack", target: "stack-id",
			invoke: func(ctx context.Context, c *client.Client, op string) *action.InvokeResponse {
				a := &StackAction{client: c}
				resp := &action.InvokeResponse{}
				a.Invoke(ctx, buildStackActionInvokeReq(ctx, stackActionSchema(ctx), op), resp)
				return resp
			},
		},
	}
}

func TestUnitActions_cancel(t *testing.T) {
	ctx := context.Background()
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			c, calls := cancelMockServer(t, `{"operation":"`+tc.request+`","status":"Complete","success":true}`)
			resp := tc.invoke(ctx, c, tc.operation)
			if resp.Diagnostics.HasError() {
				t.Fatalf("unexpected error: %s", resp.Diagnostics)
			}
			cs := calls()
			if len(cs) != 1 || cs[0].Path != "/execute" || cs[0].Type != tc.request {
				t.Fatalf("expected one %s execute call, got %+v", tc.request, cs)
			}
			if cs[0].Params[tc.param] != tc.target {
				t.Errorf("params = %v, want %s = %q", cs[0].Params, tc.param, tc.target)
			}
		})
	}
}

// A cancel that Komodo rejects, eg. because nothing is running, is reported.
func TestUnitActions_cancelFailure(t *testing.T) {
	ctx := context.Background()
	for _, tc := range cancelCases() {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := cancelMockServer(t, `{"operation":"`+tc.request+`","status":"Complete","success":false,
			 "logs":[{"stage":"Cancel","success":false,"stderr":"nothing to cancel"}]}`)
			resp := tc.invoke(ctx, c, tc.operation)
			if !resp.Diagnostics.HasError() || !strings.Contains(resp.Diagnostics.Errors()[0].Detail(), "nothing to cancel") {
				t.Fatalf("expected the failed cancel to be reported, got %v", resp.Diagnostics)
			}
		})
	}
}
