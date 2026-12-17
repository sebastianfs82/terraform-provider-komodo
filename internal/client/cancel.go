// Copyright IBM Corp. 2026
// SPDX-License-Identifier: MPL-2.0

package client

import "context"

// CancelBuildRequest cancels the running build of a Build.
type CancelBuildRequest struct {
	Build string `json:"build"`
}

// CancelRepoBuildRequest cancels the running build of a Repo.
type CancelRepoBuildRequest struct {
	Repo string `json:"repo"`
}

// CancelDeployRequest cancels the running deploy of a Deployment.
type CancelDeployRequest struct {
	Deployment string `json:"deployment"`
}

// CancelStackDeployRequest cancels the running deploy of a Stack.
type CancelStackDeployRequest struct {
	Stack string `json:"stack"`
}

// CancelActionRequest cancels a running Action.
type CancelActionRequest struct {
	Action string `json:"action"`
}

// CancelProcedureRequest cancels a running Procedure.
type CancelProcedureRequest struct {
	Procedure string `json:"procedure"`
}

// CancelBuild cancels the running build of a Build (Komodo 2.3 or later) and
// waits until Komodo has handled the request.
func (c *Client) CancelBuild(ctx context.Context, req CancelBuildRequest) error {
	return c.executeAndWait(ctx, "CancelBuild", req)
}

// CancelRepoBuild cancels the running build of a Repo (Komodo 2.3 or later)
// and waits until Komodo has handled the request.
func (c *Client) CancelRepoBuild(ctx context.Context, req CancelRepoBuildRequest) error {
	return c.executeAndWait(ctx, "CancelRepoBuild", req)
}

// CancelDeploy cancels the running deploy of a Deployment (Komodo and
// Periphery 2.4 or later) and waits until Komodo has handled the request.
func (c *Client) CancelDeploy(ctx context.Context, req CancelDeployRequest) error {
	return c.executeAndWait(ctx, "CancelDeploy", req)
}

// CancelStackDeploy cancels the running deploy of a Stack (Komodo and
// Periphery 2.4 or later) and waits until Komodo has handled the request.
func (c *Client) CancelStackDeploy(ctx context.Context, req CancelStackDeployRequest) error {
	return c.executeAndWait(ctx, "CancelStackDeploy", req)
}

// CancelAction cancels the running Action (Komodo 2.3 or later) and waits
// until Komodo has handled the request.
func (c *Client) CancelAction(ctx context.Context, req CancelActionRequest) error {
	return c.executeAndWait(ctx, "CancelAction", req)
}

// CancelProcedure cancels the running Procedure (Komodo 2.3 or later) and
// waits until Komodo has handled the request.
func (c *Client) CancelProcedure(ctx context.Context, req CancelProcedureRequest) error {
	return c.executeAndWait(ctx, "CancelProcedure", req)
}
