package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/fivetwenty-io/boshapi/internal/http"
	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
)

type cloudCheckClient struct {
	httpClient *http.Client
}

// NewCloudCheckClient creates a new cloud check client.
func NewCloudCheckClient(httpClient *http.Client) boshapi.CloudCheckClient {
	return &cloudCheckClient{httpClient: httpClient}
}

func (c *cloudCheckClient) Scan(ctx context.Context, deployment string) (*boshapi.Task, error) {
	if err := checkPathSegments("CloudCheck().Scan", "deployment", deployment); err != nil {
		return nil, err
	}

	path := "/deployments/" + url.PathEscape(deployment) + "/scans"

	resp, err := c.httpClient.Post(ctx, path, nil)

	return startedTask(resp, err, "scanning deployment "+deployment, "scan")
}

func (c *cloudCheckClient) ListProblems(ctx context.Context, deployment string) ([]boshapi.Problem, error) {
	if err := checkPathSegments("CloudCheck().ListProblems", "deployment", deployment); err != nil {
		return nil, err
	}

	path := "/deployments/" + url.PathEscape(deployment) + "/problems"

	resp, err := c.httpClient.Get(ctx, path, nil)
	if err != nil {
		return nil, fmt.Errorf("listing problems for %s: %w", deployment, err)
	}

	var problems []boshapi.Problem

	if err := json.Unmarshal(resp.Body, &problems); err != nil {
		return nil, fmt.Errorf("parsing problems: %w", err)
	}

	return problems, nil
}

func (c *cloudCheckClient) ResolveProblems(ctx context.Context, deployment string, req *boshapi.ResolveProblemsRequest) (*boshapi.Task, error) {
	if req == nil || len(req.Resolutions) == 0 {
		return nil, fmt.Errorf("resolving problems for %s: %w; nothing was sent. Map each problem ID to a "+
			"resolution name, or to nil for the automatic resolution", deployment, boshapi.ErrResolutionsRequired)
	}

	if err := checkPathSegments("CloudCheck().ResolveProblems", "deployment", deployment); err != nil {
		return nil, err
	}

	path := "/deployments/" + url.PathEscape(deployment) + "/problems"

	resp, err := c.httpClient.Put(ctx, path, req)

	return startedTask(resp, err, "resolving problems for "+deployment, "resolve")
}

func (c *cloudCheckClient) ScanAndFix(ctx context.Context, deployment string, req *boshapi.ScanAndFixRequest) (*boshapi.Task, error) {
	if err := checkPathSegments("CloudCheck().ScanAndFix", "deployment", deployment); err != nil {
		return nil, err
	}

	path := "/deployments/" + url.PathEscape(deployment) + "/scan_and_fix"

	// The director expects an object from job name to instance indices or
	// IDs, and rejects the array of name and instances pairs that the request
	// struct would encode to.
	jobs, err := scanAndFixJobs(req)
	if err != nil {
		return nil, fmt.Errorf("scan and fix for %s: %w", deployment, err)
	}

	resp, err := c.httpClient.Put(ctx, path, map[string]any{"jobs": jobs})

	return startedTask(resp, err, "scan and fix for "+deployment, "scan and fix")
}

// scanAndFixJobs turns the request into the object the director reads, from
// job name to instances, merging jobs that share a name. It refuses a request
// that would leave the director with nothing to scan, which it would report as
// a completed fix.
func scanAndFixJobs(req *boshapi.ScanAndFixRequest) (map[string][]string, error) {
	if req == nil || len(req.Jobs) == 0 {
		return nil, fmt.Errorf("%w; nothing was sent. Name at least one job and its instances",
			boshapi.ErrScanAndFixInstancesRequired)
	}

	jobs := map[string][]string{}

	for _, job := range req.Jobs {
		jobs[job.Name] = append(jobs[job.Name], job.Instances...)
	}

	for _, job := range req.Jobs {
		if len(jobs[job.Name]) == 0 {
			return nil, fmt.Errorf("%w; nothing was sent. Job %q names no instances, and the director does not "+
				"read that as every instance, so list their indices or IDs",
				boshapi.ErrScanAndFixInstancesRequired, job.Name)
		}
	}

	return jobs, nil
}
