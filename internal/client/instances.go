package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/fivetwenty-io/boshapi/v1/internal/http"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
)

type instancesClient struct {
	httpClient *http.Client
}

// NewInstancesClient creates a new instances client.
func NewInstancesClient(httpClient *http.Client) boshapi.InstancesClient {
	return &instancesClient{httpClient: httpClient}
}

func (c *instancesClient) List(ctx context.Context, deployment string) ([]boshapi.Instance, error) {
	path := fmt.Sprintf("/deployments/%s/instances", deployment)

	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("listing instances for %s: %w", deployment, err)
	}

	var instances []boshapi.Instance

	if err := json.Unmarshal(resp.Body, &instances); err != nil {
		return nil, fmt.Errorf("parsing instances: %w", err)
	}

	return instances, nil
}

func (c *instancesClient) ListDetailed(ctx context.Context, deployment string) (*boshapi.Task, error) {
	path := fmt.Sprintf("/deployments/%s/instances", deployment)
	query := url.Values{"format": {"full"}}

	resp, err := c.httpClient.Get(ctx, path, query)
	if err != nil {
		return nil, fmt.Errorf("listing detailed instances for %s: %w", deployment, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing instances task: %w", err)
	}

	return &task, nil
}

func (c *instancesClient) UpdateState(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.UpdateStateOptions) (*boshapi.Task, error) {
	path := fmt.Sprintf("/deployments/%s/jobs/%s/%s", deployment, job, indexOrID)

	resp, err := c.httpClient.Put(ctx, path, opts)
	if err != nil {
		return nil, fmt.Errorf("updating state for %s/%s/%s: %w", deployment, job, indexOrID, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing update state task: %w", err)
	}

	return &task, nil
}

func (c *instancesClient) Stop(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.UpdateStateOptions) (*boshapi.Task, error) {
	if opts == nil {
		opts = &boshapi.UpdateStateOptions{}
	}

	opts.NewState = "stopped"

	return c.UpdateState(ctx, deployment, job, indexOrID, opts)
}

func (c *instancesClient) Start(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.UpdateStateOptions) (*boshapi.Task, error) {
	if opts == nil {
		opts = &boshapi.UpdateStateOptions{}
	}

	opts.NewState = "started"

	return c.UpdateState(ctx, deployment, job, indexOrID, opts)
}

func (c *instancesClient) Restart(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.UpdateStateOptions) (*boshapi.Task, error) {
	if opts == nil {
		opts = &boshapi.UpdateStateOptions{}
	}

	opts.NewState = "restart"

	return c.UpdateState(ctx, deployment, job, indexOrID, opts)
}

func (c *instancesClient) Recreate(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.UpdateStateOptions) (*boshapi.Task, error) {
	if opts == nil {
		opts = &boshapi.UpdateStateOptions{}
	}

	opts.NewState = "recreate"

	return c.UpdateState(ctx, deployment, job, indexOrID, opts)
}

func (c *instancesClient) Ignore(ctx context.Context, deployment, instanceGroup, indexOrID string, ignore bool) error {
	path := fmt.Sprintf("/deployments/%s/instance_groups/%s/%s/ignore", deployment, instanceGroup, indexOrID)

	body := map[string]bool{"ignore": ignore}

	_, err := c.httpClient.Put(ctx, path, body)
	if err != nil {
		return fmt.Errorf("ignoring instance %s/%s/%s: %w", deployment, instanceGroup, indexOrID, err)
	}

	return nil
}

func (c *instancesClient) FetchLogs(ctx context.Context, deployment, job, indexOrID string, opts *boshapi.LogOptions) (*boshapi.Task, error) {
	path := fmt.Sprintf("/deployments/%s/jobs/%s/%s/logs", deployment, job, indexOrID)

	query := url.Values{}

	if opts != nil {
		if opts.Type != "" {
			query.Set("type", opts.Type)
		}
	}

	resp, err := c.httpClient.Get(ctx, path, query)
	if err != nil {
		return nil, fmt.Errorf("fetching logs for %s/%s/%s: %w", deployment, job, indexOrID, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing logs task: %w", err)
	}

	return &task, nil
}
