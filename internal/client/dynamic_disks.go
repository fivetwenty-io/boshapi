package client

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

type dynamicDisksClient struct {
	httpClient *http.Client
}

// NewDynamicDisksClient creates a new dynamic disks client.
func NewDynamicDisksClient(httpClient *http.Client) boshapi.DynamicDisksClient {
	return &dynamicDisksClient{httpClient: httpClient}
}

func (c *dynamicDisksClient) Provide(ctx context.Context, req *boshapi.ProvideDynamicDiskRequest) (*boshapi.Task, error) {
	resp, err := c.httpClient.Post(ctx, "/dynamic_disks/provide", req)
	if err != nil {
		return nil, fmt.Errorf("providing dynamic disk: %w", err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing provide dynamic disk task: %w", err)
	}

	return &task, nil
}

func (c *dynamicDisksClient) Detach(ctx context.Context, diskName string) (*boshapi.Task, error) {
	if diskName == "" {
		return nil, boshapi.ErrDiskNameRequired
	}

	path := fmt.Sprintf("/dynamic_disks/%s/detach", diskName)

	resp, err := c.httpClient.Post(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("detaching dynamic disk %s: %w", diskName, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing detach dynamic disk task: %w", err)
	}

	return &task, nil
}

func (c *dynamicDisksClient) Delete(ctx context.Context, diskName string) (*boshapi.Task, error) {
	if diskName == "" {
		return nil, boshapi.ErrDiskNameRequired
	}

	path := fmt.Sprintf("/dynamic_disks/%s", diskName)

	resp, err := c.httpClient.Delete(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("deleting dynamic disk %s: %w", diskName, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing delete dynamic disk task: %w", err)
	}

	return &task, nil
}
