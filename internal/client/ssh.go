package client

import (
	"context"
	"fmt"
	"net/url"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

// SSH client.
type sshClient struct {
	httpClient *http.Client
}

// NewSSHClient creates a new SSH client.
func NewSSHClient(httpClient *http.Client) boshapi.SSHClient {
	return &sshClient{httpClient: httpClient}
}

func (c *sshClient) Setup(ctx context.Context, deployment string, req *boshapi.SSHRequest) (*boshapi.Task, error) {
	return c.run(ctx, "SSHClient().Setup", "setting up", deployment, req)
}

func (c *sshClient) Cleanup(ctx context.Context, deployment string, req *boshapi.SSHRequest) (*boshapi.Task, error) {
	return c.run(ctx, "SSHClient().Cleanup", "cleaning up", deployment, req)
}

// run posts an SSH request to the director's SSH route and returns the task
// the director started. The method and the action name the public call and the
// operation in any error.
func (c *sshClient) run(ctx context.Context, method, action, deployment string, req *boshapi.SSHRequest) (*boshapi.Task, error) {
	if err := checkPathSegments(method, "deployment", deployment); err != nil {
		return nil, err
	}

	if req == nil {
		return nil, fmt.Errorf("%s SSH for %s: %w; nothing was sent. Pass the command, the target, and the "+
			"parameters", action, deployment, boshapi.ErrSSHRequestRequired)
	}

	path := "/deployments/" + url.PathEscape(deployment) + "/ssh"

	resp, err := c.httpClient.Post(ctx, path, req)
	if err != nil {
		return nil, fmt.Errorf("%s SSH for %s: %w", action, deployment, err)
	}

	task, err := resp.RequireTask()
	if err != nil {
		return nil, fmt.Errorf("parsing SSH task for %s: %w", deployment, err)
	}

	return task, nil
}
