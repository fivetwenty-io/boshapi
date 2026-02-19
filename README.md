# boshapi

[![Go Reference](https://pkg.go.dev/badge/github.com/fivetwenty-io/boshapi/v1.svg)](https://pkg.go.dev/github.com/fivetwenty-io/boshapi/v1)
[![Go Version](https://img.shields.io/github/go-mod/go-version/fivetwenty-io/boshapi)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Go client library for the [BOSH Director API](https://bosh.io/docs/director-api-v1/).

## Overview

boshapi provides a complete, type-safe Go client for all BOSH Director REST API
endpoints. It covers 29 resource client interfaces spanning deployments, releases,
stemcells, configs, tasks, events, and more. The library handles OAuth2 and Basic
authentication, automatic UAA endpoint discovery, async task polling, retry with
backoff, and TLS configuration -- with only two direct dependencies
(`go-retryablehttp` and `testify`).

## Installation

```bash
go get github.com/fivetwenty-io/boshapi/v1
```

Requires Go 1.26.0 or later.

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/fivetwenty-io/boshapi/v1/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/v1/pkg/boshclient"
)

func main() {
	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:  os.Getenv("BOSH_DIRECTOR_URL"),
		ClientID:     os.Getenv("BOSH_CLIENT"),
		ClientSecret: os.Getenv("BOSH_CLIENT_SECRET"),
	})
	if err != nil {
		log.Fatalf("Failed to create client: %v", err)
	}

	info, err := cli.GetInfo(ctx)
	if err != nil {
		log.Fatalf("Failed to get info: %v", err)
	}

	fmt.Printf("Director: %s (%s)\n", info.Name, info.Version)

	deployments, err := cli.Deployments().List(ctx, nil)
	if err != nil {
		log.Fatalf("Failed to list deployments: %v", err)
	}

	for _, d := range deployments {
		fmt.Printf("  - %s\n", d.Name)
	}
}
```

## Authentication

The client supports four authentication methods, evaluated in this order:

| Priority | Method | Config Fields |
|----------|--------|---------------|
| 1 | Static Bearer token | `AccessToken` |
| 2 | OAuth2 client credentials (UAA) | `ClientID`, `ClientSecret` |
| 3 | HTTP Basic Authentication | `Username`, `Password` |
| 4 | No credentials | _(none)_ |

When using OAuth2, the UAA token endpoint is automatically discovered from the
Director's `/info` endpoint unless you set `TokenURL` explicitly.

### Convenience Constructors

**OAuth2 client credentials** (recommended for automation):

```go
cli, err := boshclient.NewWithClientCredentials(ctx,
	"https://bosh.example.com:25555",
	"admin",
	"admin-secret",
)
```

**HTTP Basic Authentication:**

```go
cli, err := boshclient.NewWithBasicAuth(ctx,
	"https://bosh.example.com:25555",
	"admin",
	"password",
)
```

**Static Bearer token:**

```go
cli, err := boshclient.NewWithToken(ctx,
	"https://bosh.example.com:25555",
	"eyJhbGciOiJSUzI1NiIs...",
)
```

**Full configuration:**

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:   "https://bosh.example.com:25555",
	ClientID:      "admin",
	ClientSecret:  "admin-secret",
	CACert:        "/path/to/ca.pem",
	SkipTLSVerify: false,
	RetryMax:      3,
	Debug:         true,
})
```

## Configuration

The `boshapi.Config` struct accepts the following fields:

| Field | Type | Description |
|-------|------|-------------|
| `DirectorURL` | `string` | **Required.** BOSH Director URL (e.g., `https://bosh:25555`) |
| `ClientID` | `string` | OAuth2 client ID for UAA authentication |
| `ClientSecret` | `string` | OAuth2 client secret for UAA authentication |
| `Username` | `string` | Username for HTTP Basic Authentication |
| `Password` | `string` | Password for HTTP Basic Authentication |
| `AccessToken` | `string` | Static Bearer token |
| `TokenURL` | `string` | UAA token endpoint (auto-discovered if not set) |
| `CACert` | `string` | Path to CA certificate for TLS verification |
| `SkipTLSVerify` | `bool` | Skip TLS certificate verification |
| `HTTPTimeout` | `time.Duration` | HTTP request timeout |
| `RetryMax` | `int` | Maximum number of retries for failed requests |
| `RetryWaitMin` | `time.Duration` | Minimum wait time between retries |
| `RetryWaitMax` | `time.Duration` | Maximum wait time between retries |
| `UserAgent` | `string` | Custom User-Agent header |
| `ContextID` | `string` | X-Bosh-Context-Id header for correlating operations |
| `Logger` | `boshapi.Logger` | Custom logger implementation |
| `Debug` | `bool` | Enable debug logging |

## API Reference

All resource clients are accessed through the root `boshapi.Client` interface.

### Director Info

```go
info, err := cli.GetInfo(ctx)
expiries, err := cli.GetCertificateExpiry(ctx)
```

### Deployment Operations

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Deployments()` | `DeploymentsClient` | `List`, `Get`, `Deploy`, `Delete`, `Diff` |
| `Instances()` | `InstancesClient` | `List`, `ListDetailed`, `UpdateState`, `Stop`, `Start`, `Restart`, `Recreate`, `Ignore`, `FetchLogs` |
| `VMs()` | `VMsClient` | `List`, `ListDetailed`, `DeleteVM` |
| `Errands()` | `ErrandsClient` | `List`, `Run` |
| `CloudCheck()` | `CloudCheckClient` | `Scan`, `ListProblems`, `ResolveProblems`, `ScanAndFix` |
| `Snapshots()` | `SnapshotsClient` | `List`, `ListForInstance`, `Create`, `CreateForInstance`, `Delete`, `DeleteAll` |
| `SSHClient()` | `SSHClient` | `Setup` |

### Releases and Stemcells

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Releases()` | `ReleasesClient` | `List`, `Get`, `Upload`, `Delete`, `ExportRelease` |
| `Stemcells()` | `StemcellsClient` | `List`, `Upload`, `Delete` |
| `StemcellUploads()` | `StemcellUploadsClient` | `CheckUploadNeeded` |
| `Packages()` | `PackagesClient` | `MatchPackages`, `MatchCompiledPackages` |

### Configuration

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Configs()` | `ConfigsClient` | `List`, `Get`, `Create`, `Delete`, `DeleteByTypeAndName`, `Diff` |
| `CloudConfigs()` | `CloudConfigsClient` | `Get`, `Update`, `Diff` |
| `RuntimeConfigs()` | `RuntimeConfigsClient` | `Get`, `Update`, `Diff` |
| `CPIConfigs()` | `CPIConfigsClient` | `Get`, `Update`, `Diff` |

### Service Discovery

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Links()` | `LinksClient` | `List`, `Create`, `Delete`, `GetAddress` |
| `LinkProviders()` | `LinkProvidersClient` | `List` |
| `LinkConsumers()` | `LinkConsumersClient` | `List` |

### Orphaned Resources

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Disks()` | `DisksClient` | `ListOrphanDisks`, `DeleteOrphanDisk`, `AttachDisk` |
| `OrphanedVMs()` | `OrphanedVMsClient` | `List` |
| `Networks()` | `NetworksClient` | `ListOrphaned`, `DeleteOrphaned` |

### Monitoring

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Tasks()` | `TasksClient` | `List`, `Get`, `GetOutput`, `Cancel`, `PollUntilComplete` |
| `Events()` | `EventsClient` | `List`, `Get`, `Create` |
| `Locks()` | `LocksClient` | `List` |
| `Resurrection()` | `ResurrectionClient` | `Get`, `Set` |
| `Cleanup()` | `CleanupClient` | `Cleanup`, `DryRun` |

### Variables and Deployment Configs

| Accessor | Interface | Key Methods |
|----------|-----------|-------------|
| `Variables()` | `VariablesClient` | `List` |
| `DeployedVariables()` | `DeployedVariablesClient` | `Get` |
| `DeploymentConfigs()` | `DeploymentConfigsClient` | `List` |

## Async Operations

Most mutating BOSH operations (deploy, delete, errand runs, etc.) are
asynchronous. These methods return a `*Task` that you can poll to completion.

```go
// Start a deployment
task, err := cli.Deployments().Deploy(ctx, manifest, nil)
if err != nil {
	log.Fatal(err)
}

fmt.Printf("Task #%d started\n", task.ID)

// Wait for completion
completed, err := cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
	Interval: 5 * time.Second,
	Timeout:  30 * time.Minute,
})
if err != nil {
	log.Fatalf("Deploy failed: %v", err)
}

fmt.Printf("Task #%d finished: %s\n", completed.ID, completed.State)
```

`PollOptions` fields:

- `Interval` -- how often to check task status

- `Timeout` -- maximum time to wait before returning `ErrTaskTimeout`

## Error Handling

API errors from the BOSH Director are returned as `*boshapi.APIError` values
with a numeric code and description:

```go
deployments, err := cli.Deployments().List(ctx, nil)
if err != nil {
	switch {
	case boshapi.IsNotFound(err):
		fmt.Println("Resource not found")
	case boshapi.IsUnauthorized(err):
		fmt.Println("Authentication failed")
	case boshapi.IsForbidden(err):
		fmt.Println("Permission denied")
	default:
		fmt.Printf("Error: %v\n", err)
	}
}
```

### API Error Codes

| Constant | Code | Description |
|----------|------|-------------|
| `ErrorCodeNotAuthenticated` | 10000 | Not authenticated |
| `ErrorCodeNotAuthorized` | 10001 | Not authorized |
| `ErrorCodeDirectorNotFound` | 20000 | Director not found |
| `ErrorCodeBadRequest` | 40000 | Bad request |
| `ErrorCodeServerError` | 50000 | Server error |
| `ErrorCodeTaskNotFound` | 60000 | Task not found |
| `ErrorCodeDeploymentNotFound` | 70000 | Deployment not found |
| `ErrorCodeConfigTypeRequired` | 190011 | Config type is required |
| `ErrorCodeConfigNameRequired` | 190012 | Config name is required |

### Client-Side Errors

| Sentinel | Meaning |
|----------|---------|
| `ErrConfigRequired` | Config struct was nil |
| `ErrDirectorURLRequired` | DirectorURL field was empty |
| `ErrTaskTimeout` | Task polling exceeded timeout |
| `ErrTaskCancelled` | Task was cancelled |
| `ErrTaskFailed` | Task completed with error state |
| `ErrNoUAAEndpoint` | UAA endpoint not found in Director info |
| `ErrStaticTokenCannotRefresh` | Static token cannot be refreshed |
| `ErrNotImplemented` | Feature not yet implemented |

## Examples

Three example programs are included in the `examples/` directory:

- **[basic](examples/basic/main.go)** -- Connect to a Director, print info, and list deployments

- **[deployments](examples/deployments/main.go)** -- Inspect deployments with releases, stemcells, and instances

- **[tasks](examples/tasks/main.go)** -- List recent tasks and retrieve task output

Run an example with:

```bash
make run-example EXAMPLE=basic
```

Set `BOSH_DIRECTOR_URL`, `BOSH_CLIENT`, and `BOSH_CLIENT_SECRET` environment
variables before running.

## Development

```bash
git clone https://github.com/fivetwenty-io/boshapi.git
cd boshapi
make setup
```

### Make Targets

| Target | Description |
|--------|-------------|
| `make test` | Run all tests |
| `make test-race` | Run tests with race detection |
| `make coverage` | Generate test coverage report |
| `make coverage-html` | Open HTML coverage report |
| `make lint` | Run fmt and vet |
| `make golangci` | Run golangci-lint |
| `make staticcheck` | Run staticcheck analysis |
| `make security` | Run all security scans (govulncheck, gosec, trivy) |
| `make check` | Run lint, vet, staticcheck, and test |
| `make ci` | Run full CI pipeline |
| `make benchmark` | Run benchmarks |
| `make docs` | Generate Go documentation |
| `make godoc` | Start local godoc server |

See [CONTRIBUTING.md](CONTRIBUTING.md) for development guidelines.

## Project Structure

```
boshapi/
├── pkg/
│   ├── boshapi/        # Public types, interfaces, and error helpers
│   └── boshclient/     # Client constructors (New, NewWithClientCredentials, etc.)
├── internal/
│   ├── client/         # Concrete resource client implementations
│   ├── auth/           # UAA token management
│   ├── http/           # HTTP client with retry, auth, and YAML support
│   └── constants/      # Shared constants
├── examples/
│   ├── basic/          # Basic usage example
│   ├── deployments/    # Deployment inspection example
│   └── tasks/          # Task listing example
├── go.mod
├── Makefile
├── CONTRIBUTING.md
└── CHANGELOG.md
```

## License

MIT License -- see [LICENSE](LICENSE) for details.

Copyright (c) 2026 FiveTwenty Inc.
