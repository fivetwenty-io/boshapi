package client

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/fivetwenty-io/boshapi/v1/internal/http"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
)

type disksClient struct {
	httpClient *http.Client
}

// NewDisksClient creates a new disks client.
func NewDisksClient(httpClient *http.Client) boshapi.DisksClient {
	return &disksClient{httpClient: httpClient}
}

func (c *disksClient) ListOrphanDisks(ctx context.Context) ([]boshapi.OrphanDisk, error) {
	resp, err := c.httpClient.Get(ctx, "/orphan_disks", nil)
	if err != nil {
		return nil, fmt.Errorf("listing orphan disks: %w", err)
	}

	var disks []boshapi.OrphanDisk

	if err := json.Unmarshal(resp.Body, &disks); err != nil {
		return nil, fmt.Errorf("parsing orphan disks: %w", err)
	}

	return disks, nil
}

func (c *disksClient) DeleteOrphanDisk(ctx context.Context, diskCID string) (*boshapi.Task, error) {
	path := fmt.Sprintf("/orphan_disks/%s", diskCID)

	resp, err := c.httpClient.Delete(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("deleting orphan disk %s: %w", diskCID, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing delete disk task: %w", err)
	}

	return &task, nil
}

func (c *disksClient) AttachDisk(ctx context.Context, opts *boshapi.AttachDiskOptions) (*boshapi.Task, error) {
	resp, err := c.httpClient.Put(ctx, "/disks", opts)
	if err != nil {
		return nil, fmt.Errorf("attaching disk: %w", err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing attach disk task: %w", err)
	}

	return &task, nil
}
