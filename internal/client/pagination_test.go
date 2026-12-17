// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Komodo 2.3+ paginates resource lists with a default of 50 items. Every
// paginated list request must send limit 0 so all results are returned.
func TestPaginatedListsRequestAllResults(t *testing.T) {
	var got map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Type   string                 `json:"type"`
			Params map[string]interface{} `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		got = body.Params
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := NewClientWithApiKey(srv.URL, "key", "secret")
	ctx := context.Background()

	calls := map[string]func() error{
		"ListGitRepositories":   func() error { _, err := c.ListGitRepositories(ctx); return err },
		"ListStacks":            func() error { _, err := c.ListStacks(ctx); return err },
		"ListServers":           func() error { _, err := c.ListServers(ctx); return err },
		"ListBuilders":          func() error { _, err := c.ListBuilders(ctx); return err },
		"ListAlerters":          func() error { _, err := c.ListAlerters(ctx); return err },
		"ListActions":           func() error { _, err := c.ListActions(ctx); return err },
		"ListBuilds":            func() error { _, err := c.ListBuilds(ctx); return err },
		"ListFullBuilds":        func() error { _, err := c.ListFullBuilds(ctx); return err },
		"ListDeployments":       func() error { _, err := c.ListDeployments(ctx); return err },
		"ListFullDeployments":   func() error { _, err := c.ListFullDeployments(ctx); return err },
		"ListProcedures":        func() error { _, err := c.ListProcedures(ctx); return err },
		"ListResourceSyncs":     func() error { _, err := c.ListResourceSyncs(ctx); return err },
		"ListFullResourceSyncs": func() error { _, err := c.ListFullResourceSyncs(ctx); return err },
		"ListSwarms":            func() error { _, err := c.ListSwarms(ctx); return err },
		"ListTerminals":         func() error { _, err := c.ListTerminals(ctx, ListTerminalsRequest{}); return err },
	}
	for name, call := range calls {
		got = nil
		if err := call(); err != nil {
			t.Errorf("%s: unexpected error: %v", name, err)
			continue
		}
		limit, ok := got["limit"]
		if !ok || limit != float64(0) {
			t.Errorf("%s: params %v, want limit 0", name, got)
		}
	}
}
