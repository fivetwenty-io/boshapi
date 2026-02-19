package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/fivetwenty-io/boshapi/v1/internal/http"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
)

type deploymentsClient struct {
	httpClient *http.Client
}

func NewDeploymentsClient(httpClient *http.Client) boshapi.DeploymentsClient {
	return &deploymentsClient{httpClient: httpClient}
}

func (c *deploymentsClient) List(ctx context.Context, opts *boshapi.DeploymentListOptions) ([]boshapi.Deployment, error) {
	var query url.Values
	if opts != nil {
		query = opts.ToValues()
	}
	resp, err := c.httpClient.Get(ctx, "/deployments", query)
	if err != nil {
		return nil, fmt.Errorf("listing deployments: %w", err)
	}
	var deployments []boshapi.Deployment
	if err := json.Unmarshal(resp.Body, &deployments); err != nil {
		return nil, fmt.Errorf("parsing deployments: %w", err)
	}
	return deployments, nil
}

func (c *deploymentsClient) Get(ctx context.Context, name string) (*boshapi.DeploymentManifest, error) {
	path := fmt.Sprintf("/deployments/%s", name)
	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("getting deployment %s: %w", name, err)
	}
	var manifest boshapi.DeploymentManifest
	if err := json.Unmarshal(resp.Body, &manifest); err != nil {
		return nil, fmt.Errorf("parsing deployment manifest: %w", err)
	}
	return &manifest, nil
}

func (c *deploymentsClient) Deploy(ctx context.Context, manifest string, opts *boshapi.DeployOptions) (*boshapi.Task, error) {
	// BOSH Deploy sends manifest as YAML body, receives 302 redirect to task
	resp, err := c.httpClient.PostYAML(ctx, "/deployments", manifest, nil)
	if err != nil {
		return nil, fmt.Errorf("deploying: %w", err)
	}
	// HTTP client handles 302 redirect -> fetches task
	var task boshapi.Task
	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing deploy task: %w", err)
	}
	return &task, nil
}

func (c *deploymentsClient) Delete(ctx context.Context, name string, opts *boshapi.DeleteDeploymentOptions) (*boshapi.Task, error) {
	path := fmt.Sprintf("/deployments/%s", name)
	var query url.Values
	if opts != nil && opts.Force {
		query = url.Values{"force": {"true"}}
	}
	resp, err := c.httpClient.DeleteWithQuery(ctx, path, query)
	if err != nil {
		return nil, fmt.Errorf("deleting deployment %s: %w", name, err)
	}
	var task boshapi.Task
	if err := json.Unmarshal(resp.Body, &task); err != nil {
		return nil, fmt.Errorf("parsing delete task: %w", err)
	}
	return &task, nil
}

func (c *deploymentsClient) Diff(ctx context.Context, name, manifest string, opts *boshapi.DiffOptions) (*boshapi.DeploymentDiff, error) {
	path := fmt.Sprintf("/deployments/%s/diff", name)
	body := map[string]interface{}{"manifest": manifest}
	if opts != nil {
		body["redact"] = opts.Redact
	}
	resp, err := c.httpClient.Post(ctx, path, body)
	if err != nil {
		return nil, fmt.Errorf("diffing deployment %s: %w", name, err)
	}
	var diff boshapi.DeploymentDiff
	if err := json.Unmarshal(resp.Body, &diff); err != nil {
		return nil, fmt.Errorf("parsing deployment diff: %w", err)
	}
	return &diff, nil
}
