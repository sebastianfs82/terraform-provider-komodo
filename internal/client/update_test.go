// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// updateServer fakes Komodo: /execute and /write answer with the first
// update, and each GetUpdate on /read answers with the next one.
func updateServer(t *testing.T, updates ...string) (*Client, func() []string) {
	t.Helper()
	var (
		mu    sync.Mutex
		types []string
		next  = 1
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Type string `json:"type"`
		}
		_ = json.NewDecoder(r.Body).Decode(&payload)
		mu.Lock()
		defer mu.Unlock()
		types = append(types, payload.Type)
		if r.URL.Path == "/read" && payload.Type == "GetUpdate" {
			if next >= len(updates) {
				t.Errorf("unexpected GetUpdate call %d", next)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, updates[next])
			next++
			return
		}
		fmt.Fprint(w, updates[0])
	}))
	t.Cleanup(srv.Close)
	return NewClientWithApiKey(srv.URL, "key", "secret"), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), types...)
	}
}

func fastUpdatePolling(t *testing.T) {
	t.Helper()
	interval, timeout := updatePollInterval, updateWaitTimeout
	updatePollInterval, updateWaitTimeout = time.Millisecond, 5*time.Second
	t.Cleanup(func() { updatePollInterval, updateWaitTimeout = interval, timeout })
}

const failedSwarmSecretUpdate = `{"_id":{"$oid":"u1"},"operation":"CreateSwarmSecret","status":"Complete","success":false,
 "logs":[{"stage":"Create Swarm Secret","success":false,"stdout":"",
 "stderr":"<span style=\"color: red\">ERROR</span>: Failed to create swarm secret\n\n<span>TRACE</span>:\n\t<span>1</span>: The Swarm has no manager Servers configured"}]}`

func TestCreateSwarmSecret_failedUpdateIsAnError(t *testing.T) {
	c, _ := updateServer(t, failedSwarmSecretUpdate)
	err := c.CreateSwarmSecret(context.Background(), CreateSwarmSecretRequest{Swarm: "s", Name: "n", Data: "d"})
	var failed *UpdateFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("expected *UpdateFailedError, got %v", err)
	}
	want := `CreateSwarmSecret failed at stage "Create Swarm Secret": ERROR: Failed to create swarm secret TRACE: 1: The Swarm has no manager Servers configured`
	if err.Error() != want {
		t.Errorf("error = %q\nwant  %q", err.Error(), want)
	}
}

func TestExecuteAndWait_pollsUntilComplete(t *testing.T) {
	fastUpdatePolling(t)
	c, calls := updateServer(t,
		`{"_id":{"$oid":"u1"},"operation":"DeleteNetwork","status":"InProgress","success":true}`,
		`{"_id":{"$oid":"u1"},"operation":"DeleteNetwork","status":"InProgress","success":true}`,
		`{"_id":{"$oid":"u1"},"operation":"DeleteNetwork","status":"Complete","success":true}`,
	)
	if err := c.DeleteNetwork(context.Background(), DeleteNetworkRequest{Server: "s", Name: "n"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := strings.Join(calls(), ","); got != "DeleteNetwork,GetUpdate,GetUpdate" {
		t.Errorf("calls = %s", got)
	}
}

func TestExecuteAndWait_failureAfterPolling(t *testing.T) {
	fastUpdatePolling(t)
	c, _ := updateServer(t,
		`{"_id":{"$oid":"u1"},"operation":"DeleteNetwork","status":"Queued","success":true}`,
		`{"_id":{"$oid":"u1"},"status":"Complete","success":false,"logs":[{"stage":"Delete Network","success":false,"stderr":"network n is ambiguous (2 matches found based on name)\nexit status 1\n"}]}`,
	)
	err := c.DeleteNetwork(context.Background(), DeleteNetworkRequest{Server: "s", Name: "n"})
	want := `DeleteNetwork failed at stage "Delete Network": network n is ambiguous (2 matches found based on name) exit status 1`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v\nwant  %s", err, want)
	}
}

func TestExecuteAndWait_timeout(t *testing.T) {
	fastUpdatePolling(t)
	updateWaitTimeout = 0
	c, _ := updateServer(t, `{"_id":{"$oid":"u1"},"operation":"RunSync","status":"InProgress","success":true}`)
	err := c.executeAndWait(context.Background(), "RunSync", map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestExecuteAndWait_contextCanceled(t *testing.T) {
	c, _ := updateServer(t, `{"_id":{"$oid":"u1"},"operation":"RunSync","status":"InProgress","success":true}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.executeAndWait(ctx, "RunSync", map[string]string{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestExecuteAndWait_bodyWithoutUpdateIsSuccess(t *testing.T) {
	for _, body := range []string{``, `{}`, `null`, `"ok"`} {
		c, _ := updateServer(t, body)
		if err := c.executeAndWait(context.Background(), "RunSync", map[string]string{}); err != nil {
			t.Errorf("body %q: unexpected error %v", body, err)
		}
	}
}

func TestExecuteAndWait_httpError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"bad"}`)
	}))
	t.Cleanup(srv.Close)
	c := NewClientWithApiKey(srv.URL, "key", "secret")
	err := c.executeAndWait(context.Background(), "RunSync", map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "status 400") {
		t.Fatalf("expected HTTP error, got %v", err)
	}
}

func TestRemoveSwarmSecrets_notFoundFailureIgnored(t *testing.T) {
	c, _ := updateServer(t, `{"_id":{"$oid":"u1"},"operation":"RemoveSwarmSecrets","status":"Complete","success":false,
	 "logs":[{"stage":"Remove Swarm Secrets","success":false,"stderr":"Error response from daemon: secret db not found"}]}`)
	if err := c.RemoveSwarmSecrets(context.Background(), RemoveSwarmSecretsRequest{Swarm: "s", Secrets: []string{"db"}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRemoveSwarmSecrets_otherFailureReturned(t *testing.T) {
	c, _ := updateServer(t, `{"_id":{"$oid":"u1"},"operation":"RemoveSwarmSecrets","status":"Complete","success":false,
	 "logs":[{"stage":"Remove Swarm Secrets","success":false,"stderr":"secret db is in use by service web"}]}`)
	if err := c.RemoveSwarmSecrets(context.Background(), RemoveSwarmSecretsRequest{Swarm: "s", Secrets: []string{"db"}}); err == nil {
		t.Fatal("expected error")
	}
}

func TestCreateNetwork_failedUpdateIsAnError(t *testing.T) {
	c, calls := updateServer(t, `{"operation":"CreateNetwork","status":"Complete","success":false,
	 "logs":[{"stage":"Create Network","success":false,"stderr":"could not find an available, non-overlapping IPv4 address pool"}]}`)
	err := c.CreateNetwork(context.Background(), CreateNetworkRequest{Server: "s", Name: "n"})
	if err == nil || !strings.Contains(err.Error(), "non-overlapping IPv4 address pool") {
		t.Fatalf("expected address pool error, got %v", err)
	}
	if got := strings.Join(calls(), ","); got != "CreateNetwork" {
		t.Errorf("calls = %s", got)
	}
}

func TestDeployStack_waitsAndReportsFailure(t *testing.T) {
	fastUpdatePolling(t)
	c, calls := updateServer(t,
		`{"_id":{"$oid":"u1"},"operation":"DeployStack","status":"InProgress","success":true}`,
		`{"_id":{"$oid":"u1"},"operation":"DeployStack","status":"Complete","success":false,"logs":[{"stage":"Compose Up","success":false,"stderr":"manifest unknown"}]}`,
	)
	err := c.DeployStack(context.Background(), DeployStackRequest{Stack: "s"})
	want := `DeployStack failed at stage "Compose Up": manifest unknown`
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v\nwant  %s", err, want)
	}
	if got := strings.Join(calls(), ","); got != "DeployStack,GetUpdate" {
		t.Errorf("calls = %s", got)
	}
}

func TestRunJob_usesJobTimeout(t *testing.T) {
	fastUpdatePolling(t)
	timeout := jobWaitTimeout
	jobWaitTimeout = 0
	t.Cleanup(func() { jobWaitTimeout = timeout })
	c, _ := updateServer(t, `{"_id":{"$oid":"u1"},"operation":"RunBuild","status":"InProgress","success":true}`)
	err := c.RunBuild(context.Background(), RunBuildRequest{Build: "b"})
	if err == nil || !strings.Contains(err.Error(), "timed out after 0s waiting for RunBuild (update u1)") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

// flakyPollServer starts a job and answers the first failures GetUpdate calls
// with 502, as a proxy does while Komodo restarts, then reports completion.
func flakyPollServer(t *testing.T, failures int) *Client {
	t.Helper()
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/read" {
			fmt.Fprint(w, `{"_id":{"$oid":"u1"},"operation":"DeployStack","status":"InProgress","success":true}`)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if failures > 0 {
			failures--
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprint(w, `{"_id":{"$oid":"u1"},"operation":"DeployStack","status":"Complete","success":true}`)
	}))
	t.Cleanup(srv.Close)
	return NewClientWithApiKey(srv.URL, "key", "secret")
}

func TestRunJob_toleratesBriefPollFailures(t *testing.T) {
	fastUpdatePolling(t)
	c := flakyPollServer(t, 3)
	if err := c.DeployStack(context.Background(), DeployStackRequest{Stack: "s"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunJob_givesUpWhenPollingKeepsFailing(t *testing.T) {
	fastUpdatePolling(t)
	grace := updatePollGrace
	updatePollGrace = 0
	t.Cleanup(func() { updatePollGrace = grace })
	c := flakyPollServer(t, 1000)
	err := c.DeployStack(context.Background(), DeployStackRequest{Stack: "s"})
	if err == nil || !strings.Contains(err.Error(), "failed to check the status of DeployStack (update u1)") {
		t.Fatalf("expected status error, got %v", err)
	}
}
