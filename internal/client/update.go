// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Update is the record Komodo returns for an operation it runs on a server,
// such as the result of an /execute request. The operation may still be
// running when the request returns: Status is then "Queued" or "InProgress".
type Update struct {
	ID        *OID        `json:"_id,omitempty"`
	Operation string      `json:"operation"`
	Status    string      `json:"status"`
	Success   bool        `json:"success"`
	Logs      []UpdateLog `json:"logs"`
}

// UpdateLog is one stage of an Update.
type UpdateLog struct {
	Stage   string `json:"stage"`
	Success bool   `json:"success"`
	Stdout  string `json:"stdout"`
	Stderr  string `json:"stderr"`
}

const updateStatusComplete = "Complete"

// UpdateFailedError reports an operation that Komodo ran and that failed.
type UpdateFailedError struct {
	Operation string
	Stage     string
	Message   string
}

func (e *UpdateFailedError) Error() string {
	msg := fmt.Sprintf("%s failed", e.Operation)
	if e.Stage != "" {
		msg += fmt.Sprintf(" at stage %q", e.Stage)
	}
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

// These bound how long waitForUpdate polls an operation that is still running.
// They are variables for the tests.
var (
	updatePollInterval = time.Second
	// updateWaitTimeout applies to operations that manage a resource.
	updateWaitTimeout = 10 * time.Minute
	// jobWaitTimeout applies to jobs started by an action, such as builds and
	// procedures, which can run much longer.
	jobWaitTimeout = time.Hour
	// updatePollGrace is how long polling may keep failing before the wait is
	// given up. Komodo is briefly unreachable when a job redeploys Komodo
	// itself or the proxy in front of it.
	updatePollGrace = time.Minute
)

// GetUpdate reads an Update by its ID.
func (c *Client) GetUpdate(ctx context.Context, id string) (*Update, error) {
	payload := map[string]interface{}{
		"type":   "GetUpdate",
		"params": map[string]interface{}{"id": id},
	}
	resp, err := c.doRequest(ctx, "/read", payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}
	var u Update
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, fmt.Errorf("failed to decode update: %w", err)
	}
	return &u, nil
}

// waitForUpdate reads the Update in an operation's response body, waits until
// Komodo has completed it, and returns an *UpdateFailedError when it failed.
// A body that holds no Update is taken as success. It gives up after timeout.
func (c *Client) waitForUpdate(ctx context.Context, body io.Reader, timeout time.Duration) error {
	raw, err := io.ReadAll(body)
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}
	// A body that is not an Update, e.g. from a fake server, carries no
	// status to wait for.
	var u Update
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	if jsonErr := json.Unmarshal(raw, &u); jsonErr != nil || u.Status == "" {
		return nil //nolint:nilerr // not an Update: nothing to wait for
	}

	deadline := time.Now().Add(timeout)
	lastPolled := time.Now()
	for u.Status != updateStatusComplete {
		if u.ID == nil || u.ID.OID == "" {
			// Nothing to poll: trust the response.
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out after %s waiting for %s (update %s) to complete; it may still be running in Komodo", timeout, u.Operation, u.ID.OID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(updatePollInterval):
		}
		next, err := c.GetUpdate(ctx, u.ID.OID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if time.Since(lastPolled) < updatePollGrace {
				continue
			}
			return fmt.Errorf("failed to check the status of %s (update %s), which may still be running in Komodo: %w", u.Operation, u.ID.OID, err)
		}
		lastPolled = time.Now()
		if next.ID == nil {
			next.ID = u.ID
		}
		if next.Operation == "" {
			next.Operation = u.Operation
		}
		u = *next
	}

	if u.Success {
		return nil
	}
	return updateFailure(u)
}

// updateFailure builds the error for a failed Update from its first failed stage.
func updateFailure(u Update) *UpdateFailedError {
	e := &UpdateFailedError{Operation: u.Operation}
	if e.Operation == "" {
		e.Operation = "operation"
	}
	for _, l := range u.Logs {
		if !l.Success {
			e.Stage = l.Stage
			e.Message = cleanLogText(l.Stderr)
			if e.Message == "" {
				e.Message = cleanLogText(l.Stdout)
			}
			break
		}
	}
	return e
}

var htmlTag = regexp.MustCompile(`<[^>]*>`)

// cleanLogText turns Komodo's HTML-formatted log output into plain text.
func cleanLogText(s string) string {
	s = html.UnescapeString(htmlTag.ReplaceAllString(s, ""))
	lines := strings.Split(s, "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, " ")
}

// executeAndWait sends an /execute request and waits for the operation to
// complete, returning an error if the request or the operation failed.
func (c *Client) executeAndWait(ctx context.Context, operation string, params interface{}) error {
	return c.requestAndWait(ctx, "/execute", operation, params, updateWaitTimeout)
}

// runJob is executeAndWait for jobs started by an action: it allows them
// jobWaitTimeout to complete.
func (c *Client) runJob(ctx context.Context, operation string, params interface{}) error {
	return c.requestAndWait(ctx, "/execute", operation, params, jobWaitTimeout)
}

// requestAndWait sends a request whose response is an Update and waits for
// the operation to complete, returning an error if the request or the
// operation failed.
func (c *Client) requestAndWait(ctx context.Context, path, operation string, params interface{}, timeout time.Duration) error {
	payload := map[string]interface{}{
		"type":   operation,
		"params": params,
	}
	resp, err := c.doRequest(ctx, path, payload)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("API request failed with status %d: %s", resp.StatusCode, string(body))
	}
	return c.waitForUpdate(ctx, resp.Body, timeout)
}
