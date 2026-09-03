package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

type errandsClient struct {
	httpClient *http.Client
}

// NewErrandsClient creates a new errands client.
func NewErrandsClient(httpClient *http.Client) boshapi.ErrandsClient {
	return &errandsClient{httpClient: httpClient}
}

func (c *errandsClient) List(ctx context.Context, deployment string) ([]boshapi.Errand, error) {
	path := "/deployments/" + url.PathEscape(deployment) + "/errands"

	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("listing errands for %s: %w", deployment, err)
	}

	var errands []boshapi.Errand

	if err := json.Unmarshal(resp.Body, &errands); err != nil {
		return nil, fmt.Errorf("parsing errands: %w", err)
	}

	return errands, nil
}

func (c *errandsClient) Run(ctx context.Context, deployment, errandName string, opts *boshapi.RunErrandOptions) (*boshapi.Task, error) {
	path := "/deployments/" + url.PathEscape(deployment) + "/errands/" + url.PathEscape(errandName) + "/runs"

	resp, err := c.httpClient.Post(ctx, path, opts)
	if err != nil {
		return nil, fmt.Errorf("running errand %s on %s: %w", errandName, deployment, err)
	}

	var task boshapi.Task

	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing errand task: %w", err)
	}

	return &task, nil
}
