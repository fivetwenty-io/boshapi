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
	path := "/deployments/" + url.PathEscape(deployment) + "/ssh"

	resp, err := c.httpClient.Post(ctx, path, req)
	if err != nil {
		return nil, fmt.Errorf("setting up SSH for %s: %w", deployment, err)
	}

	task, err := resp.RequireTask()
	if err != nil {
		return nil, fmt.Errorf("parsing SSH task: %w", err)
	}

	return task, nil
}
