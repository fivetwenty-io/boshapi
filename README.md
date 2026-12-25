# boshapi

[![Go Reference](https://pkg.go.dev/badge/github.com/fivetwenty-io/boshapi.svg)](https://pkg.go.dev/github.com/fivetwenty-io/boshapi) [![Go Version](https://img.shields.io/github/go-mod/go-version/fivetwenty-io/boshapi)](go.mod) [![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Go client library for the [BOSH Director API](https://bosh.io/docs/director-api-v1/).

## Features

- Complete API coverage with 31 typed resource client interfaces (BOSH Director v284.0.3)

- Type-safe interfaces for every BOSH Director endpoint

- Four authentication methods with automatic UAA endpoint discovery

- Async task handling with `PollUntilComplete`

- Retries with exponential backoff that resend only what is safe to resend

- Context support for cancellation and deadlines

- Operation tracking via `X-Bosh-Context-Id` header

- Minimal dependencies (2 direct: `go-retryablehttp`, `testify`)

- Interface-based architecture for clean mocking and testability

## Overview

boshapi provides a complete, type-safe Go client for all BOSH Director REST API endpoints, tracking BOSH Director v284.0.3. It covers 31 resource client interfaces spanning deployments, releases, stemcells, configs, tasks, events, dynamic disks, and more. The library handles OAuth2 and Basic authentication, automatic UAA endpoint discovery, async task polling, retry with backoff, and TLS configuration, with only two direct dependencies (`go-retryablehttp` and `testify`). The module's minor version tracks the director's API version, so v0.284.x follows director v284, and the patch version is boshapi's own. While the module is below 1.0, a patch release can change the API, so read the [CHANGELOG](CHANGELOG.md) before you upgrade.

The library uses a two-package design. The `boshapi` package (`pkg/boshapi`) defines all public types, interfaces, error helpers, and option structs. The `boshclient` package (`pkg/boshclient`) provides constructor functions that wire configuration, transport, authentication, and API endpoint discovery into a concrete `boshapi.Client`. Consumers import both packages: `boshapi` for types and `boshclient` for construction.

The `Client` interface follows a composite hierarchy. At the top level, `Client` embeds `DirectorClient` (for `/info` and certificate expiry) and `ResourceClients`. `ResourceClients` composes seven domain-group interfaces, each grouping related resource clients. For example, `DeploymentOperationsClient` groups `DeploymentsClient`, `InstancesClient`, `VMsClient`, `ResourcesClient`, `ErrandsClient`, `CloudCheckClient`, `SnapshotsClient`, and `SSHClient`. This structure lets you accept exactly the interface surface you need in function signatures, improving testability and reducing mock boilerplate.

## Installation

```bash
go get github.com/fivetwenty-io/boshapi
```

Requires Go 1.27.5 or later.

## Quick Start

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/fivetwenty-io/boshapi/pkg/boshapi"
	"github.com/fivetwenty-io/boshapi/pkg/boshclient"
)

func main() {
	ctx := context.Background()

	cli, err := boshclient.New(ctx, &boshapi.Config{
		DirectorURL:  os.Getenv("BOSH_DIRECTOR_URL"),
		ClientID:     os.Getenv("BOSH_CLIENT"),
		ClientSecret: os.Getenv("BOSH_CLIENT_SECRET"),
		RetryMax:     3,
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

The quick start sets `RetryMax` to 3 because the client never retries a request when `RetryMax` is 0. [Retries and Idempotency](#retries-and-idempotency) says what the client resends and what it leaves to you.

## Architecture

The interface hierarchy follows a composite pattern, allowing consumers to accept narrow interfaces for testability.

```mermaid
graph TD
    Client["Client"]
    DirectorClient["DirectorClient"]
    ResourceClients["ResourceClients"]
    InfoClient["InfoClient"]

    Client --> DirectorClient
    Client --> ResourceClients
    DirectorClient --> InfoClient

    InfoClient -.- GetInfo["GetInfo(ctx) (*Info, error)"]
    InfoClient -.- GetCertExpiry["GetCertificateExpiry(ctx) ([]CertificateExpiry, error)"]

    DeploymentOps["DeploymentOperationsClient"]
    ReleasesStemcells["ReleasesStemcellsClient"]
    Configuration["ConfigurationClient"]
    Discovery["DiscoveryClient"]
    OrphanedResources["OrphanedResourcesClient"]
    DynamicDiskOps["DynamicDiskOperationsClient"]
    Monitoring["MonitoringClient"]
    VariablesConfigs["VariablesDeploymentConfigsClient"]

    ResourceClients --> DeploymentOps
    ResourceClients --> ReleasesStemcells
    ResourceClients --> Configuration
    ResourceClients --> Discovery
    ResourceClients --> OrphanedResources
    ResourceClients --> DynamicDiskOps
    ResourceClients --> Monitoring
    ResourceClients --> VariablesConfigs

    DeploymentOps --> DeploymentsClient
    DeploymentOps --> InstancesClient
    DeploymentOps --> VMsClient
    DeploymentOps --> ResourcesClient
    DeploymentOps --> ErrandsClient
    DeploymentOps --> CloudCheckClient
    DeploymentOps --> SnapshotsClient
    DeploymentOps --> SSHClient

    ReleasesStemcells --> ReleasesClient
    ReleasesStemcells --> StemcellsClient
    ReleasesStemcells --> StemcellUploadsClient
    ReleasesStemcells --> PackagesClient

    Configuration --> ConfigsClient
    Configuration --> CloudConfigsClient
    Configuration --> RuntimeConfigsClient
    Configuration --> CPIConfigsClient

    Discovery --> LinksClient
    Discovery --> LinkProvidersClient
    Discovery --> LinkConsumersClient

    OrphanedResources --> DisksClient
    OrphanedResources --> OrphanedVMsClient
    OrphanedResources --> NetworksClient

    DynamicDiskOps --> DynamicDisksClient

    Monitoring --> TasksClient
    Monitoring --> EventsClient
    Monitoring --> LocksClient
    Monitoring --> ResurrectionClient
    Monitoring --> CleanupClient

    VariablesConfigs --> VariablesClient
    VariablesConfigs --> DeployedVariablesClient
    VariablesConfigs --> DeploymentConfigsClient
```

### Two-Package Import Pattern

```go
import (
    "github.com/fivetwenty-io/boshapi/pkg/boshapi"    // types and interfaces
    "github.com/fivetwenty-io/boshapi/pkg/boshclient"  // constructors
)
```

The separation exists so that consumers can depend on the `boshapi` package for types and interfaces without pulling in any implementation details. Test code can mock any resource client interface from `boshapi` without importing `boshclient` at all.

## Authentication

With `Config.Auth` left at its zero value, `boshapi.AuthFromConfig`, the client uses the first of these that the config sets:

| Priority | Method | Config Fields |
|----------|--------|---------------|
| 1 | Static Bearer token | `AccessToken` |
| 2 | OAuth2 client credentials (UAA) | `ClientID`, `ClientSecret` |
| 3 | HTTP Basic Authentication | `Username`, `Password` |
| 4 | No credentials | _(none)_ |

A pair with only one half set, such as `ClientID` without `ClientSecret`, is refused with an error that wraps `boshapi.ErrInvalidAuthConfig`, unless a method higher in the table is already completely set.

When the config holds client credentials and no `TokenURL`, the client reads the UAA URL from the director's `/info` on the first request that needs a token. Building a client never sends a request, and `New` works on a copy of the config, so it never writes into the caller's struct.

### Convenience Constructors

Each convenience constructor sets `RetryMax` to 3. To choose another value, build a `Config` and call `boshclient.New`.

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
})
```

### UAA Endpoint Discovery

When the config holds client credentials and no `TokenURL`, the first request that needs credentials sends `GET /info` to the director without credentials, under that request's context and through the client's own transport, so a private `CACert` is trusted. The client reads the UAA URL from `user_authentication.options.url` and appends `/oauth/token`. You only need the director URL and client credentials.

A discovery that succeeds is kept for the life of the client. One that fails, including one whose context ended, is not kept, so the next request tries again, and the client never falls back to other credentials. When many requests start together, one of them discovers and the others wait for it, each only as long as its own context lasts. A failed discovery returns a `*boshapi.AuthError` with `Stage` set to `discovery`, and the request is never sent. `GetInfo` also sends no credentials, so it never triggers discovery, and the director leaves `Info.User` empty.

When a discovery or a token request fails, the calls that were waiting for it get the same error, and a later call tries again. There are two exceptions. If the attempt failed after its own caller's context had ended, one of the waiting calls tries instead. A waiting call that allows retries also tries for itself when the failed attempt was made under `boshapi.WithoutRetries`.

A director whose `/info` names HTTP Basic instead of UAA fails discovery with an error that points at `AuthDiscover`. Set `Auth` to `boshapi.AuthDiscover` to send `ClientID` and `ClientSecret` the way the director asks, as UAA client credentials or as HTTP Basic:

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     3,
	Auth:         boshapi.AuthDiscover,
})
```

`AuthDiscover` needs `ClientID` and `ClientSecret`, and it refuses a config that also sets `AccessToken`, `TokenURL`, `Username`, or `Password`, with an error that wraps `boshapi.ErrInvalidAuthConfig`.

A director reached over `https` that names a UAA at an `http` URL also fails discovery, because the token request would send the client secret unencrypted. If you want to use that UAA anyway, set `TokenURL` to its `/oauth/token` endpoint and leave `Auth` at `boshapi.AuthFromConfig`.

To skip discovery (e.g., when the Director is behind a proxy that requires auth for `/info`), set `TokenURL` explicitly:

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     3,
	TokenURL:     "https://uaa.example.com:8443/oauth/token",
})
```

### Token Refresh

The client gets a UAA token on the first request that needs one and replaces it 30 seconds before it expires. The client-credentials grant sends no `scope`, so UAA grants the client's own authorities, as the bosh CLI does. A client that holds a director-specific scope rather than `bosh.admin` works.

Only one token request runs at a time. When a token is about to expire, or when the director answers 401 to many requests that carried the same token, one request asks UAA for a new token and the others use it. After a 401, the client replaces the token that the rejected request carried and sends that request once more. A token request is retried up to `RetryMax` times on dial errors, timeouts, connection resets, EOF, and 5xx answers, because a token grant has no side effects.

When UAA refuses or cannot be reached, the request is never sent and the error is a `*boshapi.AuthError` with `Stage` set to `token`. Its text names the director, the token URL, UAA's status, error code, and description, and the likely cause, such as a wrong client secret (`invalid_client`), a UAA certificate that `CACert` does not trust, or an unreachable UAA. It never holds the client secret or a token.

Static bearer tokens (`AccessToken`) cannot be refreshed. When the director answers 401 to one, the error is the 401 `*APIError` and also matches `ErrStaticTokenCannotRefresh` with `errors.Is`.

## Configuration

The `boshapi.Config` struct accepts the following fields:

| Field | Type | Description |
|-------|------|-------------|
| `DirectorURL` | `string` | **Required.** BOSH Director URL (e.g., `https://bosh:25555`). It gets `https://` when it has no scheme. It may not have a path other than a single trailing slash, and it may not have a query or a fragment |
| `ClientID` | `string` | OAuth2 client ID for UAA authentication |
| `ClientSecret` | `string` | OAuth2 client secret for UAA authentication |
| `Username` | `string` | Username for HTTP Basic Authentication |
| `Password` | `string` | Password for HTTP Basic Authentication |
| `AccessToken` | `string` | Static Bearer token |
| `TokenURL` | `string` | UAA token endpoint (read from the director's `/info` on first use if not set) |
| `Auth` | `boshapi.AuthMode` | `AuthFromConfig` (default) uses the credentials in the config; `AuthDiscover` sends `ClientID` and `ClientSecret` the way the director's `/info` asks |
| `CACert` | `string` | A private CA, as PEM text or as the path to a PEM file, trusted in addition to the system roots |
| `SkipTLSVerify` | `bool` | Skip TLS certificate verification for the director and for UAA (development only) |
| `HTTPClient` | `*http.Client` | A client of your own that sends every request, including the `GET /info` that discovers UAA and the token requests. It supplies the transport, so it carries its own TLS trust, and setting it together with `CACert` or `SkipTLSVerify` fails with `ErrInvalidHTTPConfig`. See the field's documentation for the timeout rules |
| `MaxResponseBytes` | `int64` | Caps the body of every success answer, including downloads. A body over the cap returns a `*boshapi.ResponseTooLargeError`. 0, the default, means no cap |
| `HTTPTimeout` | `time.Duration` | How long one request attempt may take, and how long the director may take to start answering it (default: 60s) |
| `RetryMax` | `int` | Maximum number of retries for a request that is safe to resend. 0, the zero value, means one attempt and no retry, so set it explicitly. A value of 3 suits most directors |
| `RetryWaitMin` | `time.Duration` | Minimum wait time between retries |
| `RetryWaitMax` | `time.Duration` | Maximum wait time between retries |
| `UserAgent` | `string` | Custom User-Agent header |
| `Logger` | `boshapi.Logger` | Custom logger implementation |
| `Debug` | `bool` | Log each request and response to `Logger`. It does nothing without a `Logger` |

### TLS Configuration

The client builds one transport and uses it for director requests, UAA token requests, and the `GET /info` request that discovers UAA. A private CA or a skip-verify setting therefore applies to all three. The transport trusts the system root certificates plus the certificates in `CACert`, and it requires TLS 1.2 or later.

`CACert` takes either PEM text or the path to a PEM file. A value that holds a `-----BEGIN` marker anywhere is read as PEM, so text before the first marker, such as the details that `openssl x509 -text` prints, is ignored, and any other value is read as a file path. A value that cannot be used makes construction fail with an error that wraps `boshapi.ErrInvalidCACert`. The error says whether the path could not be read or the PEM held no certificate, and what to check. A bundle with a certificate block that is corrupt or cut short is refused too, so a CA is never left out without a word.

**File path:**

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     3,
	CACert:       "/var/vcap/jobs/director/config/ca.pem",
})
```

**PEM string:**

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     3,
	CACert:       "-----BEGIN CERTIFICATE-----\nMIID...\n-----END CERTIFICATE-----",
})
```

**Skip verification** (development only):

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:   "https://192.168.50.6:25555",
	ClientID:      "admin",
	ClientSecret:  "admin-secret",
	RetryMax:      3,
	SkipTLSVerify: true,
})
```

`SkipTLSVerify` turns off certificate verification for the director and for UAA, so use it only against a director you can trust by other means. A certificate verification failure is never retried, because a resend cannot fix it.

#### Request timeout

`HTTPTimeout` limits one attempt of one request, and it limits how long the director may take to start answering. It is 60 seconds when it is zero. Dialing is limited to 30 seconds and the TLS handshake to 10 seconds, whatever `HTTPTimeout` says. A request that is retried gets a fresh `HTTPTimeout` for each attempt.

A download from `Resources().Download` is the exception. `HTTPTimeout` bounds only the wait for the response headers, and the context you pass bounds the body, so a large resource is not cut off after 60 seconds.

`HTTPTimeout` still limits the bodies that the client reads itself once their headers have arrived, which include the answer to an upload and the error answer to a download.

### Operation Tracking

Put a context ID in the request's `context.Context` with `boshapi.WithContextID`, and the client sends it in the `X-Bosh-Context-Id` header of every request made with that context. The BOSH Director records the value on the task for some calls only. They are `Deployments().Deploy` and `Delete`, the instance state changes (`UpdateState`, `UpdateJobState`, `Stop`, `Start`, `Restart`, `Recreate`, and the four `...Instance` actions), and `Errands().Run`. You can find one of those tasks by its context ID when you lose the answer. The director accepts at most 64 characters, and the client refuses to send a longer ID. `WithContextID` panics on an empty ID. When a request fails, the `TransportError`, `RedirectError`, and `TaskAnswerError` it returns carry the ID in their `ContextID` field. When the outcome is unknown, their message also says whether a lookup by that ID can work.

```go
ctx = boshapi.WithContextID(ctx, "pipeline-deploy-cf-20260219")

task, err := cli.Deployments().Deploy(ctx, manifest, nil)

// Later, find the tasks that carried the ID. Verbose 2 lists every type
// of task.
tasks, err := cli.Tasks().List(ctx, &boshapi.TaskListOptions{
	ContextID: "pipeline-deploy-cf-20260219",
	Verbose:   2,
})
```

## API Reference

All resource clients are accessed through the root `boshapi.Client` interface. Methods that return `*Task` are asynchronous -- poll the task to completion with `Tasks().PollUntilComplete()`. Methods that return only `error` are synchronous void operations. Methods that return a typed value are synchronous reads.

### Director Info

```go
GetInfo(ctx context.Context) (*Info, error)
GetCertificateExpiry(ctx context.Context) ([]CertificateExpiry, error)
```

### Deployment Operations

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Deployments()` | `DeploymentsClient` | `List(ctx, *DeploymentListOptions) ([]Deployment, error)` |
| | | `Get(ctx, name string) (*DeploymentManifest, error)` |
| | | `Deploy(ctx, manifest string, *DeployOptions) (*Task, error)` |
| | | `Delete(ctx, name string, *DeleteDeploymentOptions) (*Task, error)` |
| | | `Diff(ctx, name string, manifest string, *DiffOptions) (*DeploymentDiff, error)` |
| | | `CertificateExpiry(ctx, name string) ([]DeploymentCertificateExpiry, error)` |
| `Instances()` | `InstancesClient` | `List(ctx, deployment string) ([]Instance, error)` |
| | | `ListDetailed(ctx, deployment string) (*Task, error)` |
| | | `Get(ctx, deployment, job, indexOrID string) (*InstanceSummary, error)` |
| | | `UpdateState(ctx, deployment, job, indexOrID string, *UpdateStateOptions) (*Task, error)` |
| | | `UpdateJobState(ctx, deployment, job string, *UpdateStateOptions) (*Task, error)` |
| | | `Stop(ctx, deployment, job, indexOrID string, *UpdateStateOptions) (*Task, error)` |
| | | `Start(ctx, deployment, job, indexOrID string, *UpdateStateOptions) (*Task, error)` |
| | | `Restart(ctx, deployment, job, indexOrID string, *UpdateStateOptions) (*Task, error)` |
| | | `Recreate(ctx, deployment, job, indexOrID string, *UpdateStateOptions) (*Task, error)` |
| | | `StopInstance(ctx, deployment, instanceGroup, indexOrID string, *StopInstanceOptions) (*Task, error)` |
| | | `StartInstance(ctx, deployment, instanceGroup, indexOrID string) (*Task, error)` |
| | | `RestartInstance(ctx, deployment, instanceGroup, indexOrID string, *RestartInstanceOptions) (*Task, error)` |
| | | `RecreateInstance(ctx, deployment, instanceGroup, indexOrID string, *RecreateInstanceOptions) (*Task, error)` |
| | | `Ignore(ctx, deployment, instanceGroup, indexOrID string, ignore bool) error` |
| | | `FetchLogs(ctx, deployment, job, indexOrID string, *LogOptions) (*Task, error)` |
| `VMs()` | `VMsClient` | `List(ctx, deployment string) ([]VM, error)` |
| | | `ListDetailed(ctx, deployment string) (*Task, error)` |
| | | `DeleteVM(ctx, vmCID string) (*Task, error)` |
| `Resources()` | `ResourcesClient` | `Download(ctx, blobstoreID string) (io.ReadCloser, error)` |
| `Errands()` | `ErrandsClient` | `List(ctx, deployment string) ([]Errand, error)` |
| | | `Run(ctx, deployment, errandName string, *RunErrandOptions) (*Task, error)` |
| `CloudCheck()` | `CloudCheckClient` | `Scan(ctx, deployment string) (*Task, error)` |
| | | `ListProblems(ctx, deployment string) ([]Problem, error)` |
| | | `ResolveProblems(ctx, deployment string, *ResolveProblemsRequest) (*Task, error)` |
| | | `ScanAndFix(ctx, deployment string, *ScanAndFixRequest) (*Task, error)` |
| `Snapshots()` | `SnapshotsClient` | `List(ctx, deployment string) ([]Snapshot, error)` |
| | | `ListForInstance(ctx, deployment, job string, index int) ([]Snapshot, error)` |
| | | `Create(ctx, deployment string) (*Task, error)` |
| | | `CreateForInstance(ctx, deployment, job, indexOrID string) (*Task, error)` |
| | | `DeleteAll(ctx, deployment string) (*Task, error)` |
| | | `Delete(ctx, deployment, snapshotCID string) (*Task, error)` |
| `SSHClient()` | `SSHClient` | `Setup(ctx, deployment string, *SSHRequest) (*Task, error)` |
| | | `Cleanup(ctx, deployment string, *SSHRequest) (*Task, error)` |

### Releases and Stemcells

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Releases()` | `ReleasesClient` | `List(ctx) ([]Release, error)` |
| | | `Get(ctx, name string, *ReleaseGetOptions) (*ReleaseDetail, error)` |
| | | `Upload(ctx, *UploadReleaseOptions) (*Task, error)` |
| | | `UploadFile(ctx, *UploadReleaseFileOptions) (*Task, error)` |
| | | `Delete(ctx, name string, *DeleteReleaseOptions) (*Task, error)` |
| | | `ExportRelease(ctx, *ExportReleaseRequest) (*Task, error)` |
| | | `GetJob(ctx, releaseName, jobName, fingerprint string) (*ReleaseJobDetail, error)` |
| `Stemcells()` | `StemcellsClient` | `List(ctx) ([]Stemcell, error)` |
| | | `Upload(ctx, *UploadStemcellOptions) (*Task, error)` |
| | | `UploadFile(ctx, *UploadStemcellFileOptions) (*Task, error)` |
| | | `Delete(ctx, name, version string, *DeleteStemcellOptions) (*Task, error)` |
| `StemcellUploads()` | `StemcellUploadsClient` | `CheckUploadNeeded(ctx, name, version string) (bool, error)` |
| `Packages()` | `PackagesClient` | `MatchPackages(ctx, yaml string) ([]string, error)` |
| | | `MatchCompiledPackages(ctx, yaml string) ([]string, error)` |
| | | `DownloadBlob(ctx, blobstoreID string) (io.ReadCloser, error)` |

### Configuration

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Configs()` | `ConfigsClient` | `List(ctx, *ConfigListOptions) ([]ConfigEntry, error)` |
| | | `Get(ctx, id string) (*ConfigEntry, error)` |
| | | `Create(ctx, *CreateConfigRequest) (*ConfigEntry, error)` |
| | | `Delete(ctx, id string) error` |
| | | `DeleteByTypeAndName(ctx, configType, name string) error` |
| | | `Diff(ctx, *ConfigDiffRequest) (*ConfigDiff, error)` |
| `CloudConfigs()` | `CloudConfigsClient` | `Get(ctx, *CloudConfigListOptions) ([]ConfigRevision, error)` |
| | | `Update(ctx, yaml string, *UpdateCloudConfigOptions) error` |
| | | `Diff(ctx, yaml string, *DiffOptions) (*ConfigDiff, error)` |
| `RuntimeConfigs()` | `RuntimeConfigsClient` | `Get(ctx, *RuntimeConfigListOptions) ([]ConfigRevision, error)` |
| | | `Update(ctx, yaml string, *UpdateRuntimeConfigOptions) error` |
| | | `Diff(ctx, yaml string, *DiffOptions) (*ConfigDiff, error)` |
| `CPIConfigs()` | `CPIConfigsClient` | `Get(ctx, *CPIConfigListOptions) ([]ConfigRevision, error)` |
| | | `Update(ctx, yaml string) error` |
| | | `Diff(ctx, yaml string, *DiffOptions) (*ConfigDiff, error)` |

`Configs().List` always sends the `latest` query parameter, true or false, and it sends `limit` when `ConfigListOptions.Limit` is positive. A nil options value, or one with `Latest` false, lists every version of every config, so set `Latest: true` and leave `Limit` at zero to get only the current ones. A positive `Limit` wins over `Latest`.

### Service Discovery

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Links()` | `LinksClient` | `List(ctx, deployment string) ([]Link, error)` |
| | | `Create(ctx, *CreateLinkRequest) (*Link, error)` |
| | | `Delete(ctx, linkID string) error` |
| | | `GetAddress(ctx, *LinkAddressOptions) (*LinkAddress, error)` |
| `LinkProviders()` | `LinkProvidersClient` | `List(ctx, deployment string) ([]LinkProvider, error)` |
| `LinkConsumers()` | `LinkConsumersClient` | `List(ctx, deployment string) ([]LinkConsumer, error)` |

### Orphaned Resources

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Disks()` | `DisksClient` | `ListOrphanDisks(ctx) ([]OrphanDisk, error)` |
| | | `DeleteOrphanDisk(ctx, diskCID string) (*Task, error)` |
| | | `AttachDisk(ctx, *AttachDiskOptions) (*Task, error)` |
| `OrphanedVMs()` | `OrphanedVMsClient` | `List(ctx) ([]OrphanedVM, error)` |
| `Networks()` | `NetworksClient` | `ListOrphaned(ctx) ([]OrphanedNetwork, error)` |
| | | `DeleteOrphaned(ctx, name string) (*Task, error)` |

### Dynamic Disks

`Provide`, `Detach`, and `Delete` require BOSH Director v283.0.0 or later. `List`, `Create`, and `Attach` require v283.1.2 or later.

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `DynamicDisks()` | `DynamicDisksClient` | `List(ctx) ([]DynamicDisk, error)` |
| | | `Create(ctx, *CreateDynamicDiskRequest) (*Task, error)` |
| | | `Attach(ctx, diskName string, *AttachDynamicDiskRequest) (*Task, error)` |
| | | `Provide(ctx, *ProvideDynamicDiskRequest) (*Task, error)` |
| | | `Detach(ctx, diskName string) (*Task, error)` |
| | | `Delete(ctx, diskName string) (*Task, error)` |

### Monitoring

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Tasks()` | `TasksClient` | `List(ctx, *TaskListOptions) ([]Task, error)` |
| | | `Get(ctx, id int) (*Task, error)` |
| | | `GetOutput(ctx, id int, *TaskOutputOptions) (string, error)` |
| | | `GetOutputRange(ctx, id int, *TaskOutputOptions, from, to int64) (*TaskOutputRange, error)` |
| | | `Cancel(ctx, id int) error` |
| | | `CancelMatching(ctx, *CancelTasksRequest) error` |
| | | `PollUntilComplete(ctx, id int, *PollOptions) (*Task, error)` |
| `Events()` | `EventsClient` | `List(ctx, *EventListOptions) ([]Event, error)` |
| | | `Get(ctx, id string) (*Event, error)` |
| | | `Create(ctx, *CreateEventRequest) error` |
| `Locks()` | `LocksClient` | `List(ctx) ([]Lock, error)` |
| `Resurrection()` | `ResurrectionClient` | `Get(ctx) (bool, error)` |
| | | `Set(ctx, paused bool) error` |
| `Cleanup()` | `CleanupClient` | `Cleanup(ctx, *CleanupRequest) (*Task, error)` |
| | | `DryRun(ctx, *CleanupDryRunOptions) (*CleanupDryRunResult, error)` |

`Resurrection().Get` returns true when the resurrector is paused, which is the opposite of the `resurrection` flag the director sends.

### Variables and Deployment Configs

| Accessor | Interface | Method Signatures |
|----------|-----------|-------------------|
| `Variables()` | `VariablesClient` | `List(ctx, deployment string) ([]Variable, error)` |
| `DeployedVariables()` | `DeployedVariablesClient` | `Get(ctx, variableName string) (*DeployedVariableUsage, error)` |
| `DeploymentConfigs()` | `DeploymentConfigsClient` | `List(ctx, *DeploymentConfigListOptions) ([]DeploymentConfig, error)` |

## Usage Guide

### Deploy a Manifest and Poll to Completion

```go
manifest := `---
name: my-deployment
releases:
- name: my-release
  version: latest
stemcells:
- alias: default
  os: ubuntu-jammy
  version: latest
...`

// Start the deployment
task, err := cli.Deployments().Deploy(ctx, manifest, &boshapi.DeployOptions{
	Fix:    true,
	DryRun: false,
})
if err != nil {
	log.Fatalf("Deploy failed: %v", err)
}

fmt.Printf("Task #%d started\n", task.ID)

// Poll until the task completes
completed, err := cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
	Interval: 5 * time.Second,
	Timeout:  30 * time.Minute,
})
if err != nil {
	// Check if the task itself ended in error, cancelled, or timeout (vs. a
	// wait that stopped before the task did)
	var taskErr *boshapi.TaskError
	if errors.As(err, &taskErr) {
		log.Fatalf("Task #%d ended %s: %s", taskErr.Task.ID, taskErr.Task.State, taskErr.Task.Result)
	}

	log.Fatalf("Polling error: %v", err)
}

fmt.Printf("Task #%d completed: %s\n", completed.ID, completed.State)
```

### Manage Cloud Config

```go
// Get the current cloud config
configs, err := cli.CloudConfigs().Get(ctx, &boshapi.CloudConfigListOptions{
	Limit: 1,
})
if err != nil {
	log.Fatal(err)
}

if len(configs) > 0 {
	fmt.Printf("Current cloud config (stored %s):\n%s\n", configs[0].CreatedAt, configs[0].Properties)
}

// Diff proposed changes against current config
newConfig := `---
azs:
- name: z1
  cloud_properties:
    availability_zone: us-east-1a
...`

diff, err := cli.CloudConfigs().Diff(ctx, newConfig, nil)

// A diff the director cannot compute comes back as a *DiffError. Its text is
// the first line of the director's message, and Message holds all of it.
var diffErr *boshapi.DiffError
if errors.As(err, &diffErr) {
	log.Fatalf("the director rejected the config: %s", diffErr.Message)
}
if err != nil {
	log.Fatal(err)
}

fmt.Printf("Diff contains %d change(s)\n", len(diff.Diff))

// Apply the new cloud config
err = cli.CloudConfigs().Update(ctx, newConfig, nil)
if err != nil {
	log.Fatal(err)
}
```

### Instance Lifecycle Operations

```go
deployment := "cf"
job := "diego-cell"
indexOrID := "0"

// Stop an instance (with skip_drain)
task, err := cli.Instances().Stop(ctx, deployment, job, indexOrID, &boshapi.UpdateStateOptions{
	SkipDrain: true,
})
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	log.Fatal(err)
}

// Restart the instance
task, err = cli.Instances().Restart(ctx, deployment, job, indexOrID, nil)
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	log.Fatal(err)
}

// Recreate with a hard stop
task, err = cli.Instances().Recreate(ctx, deployment, job, indexOrID, &boshapi.UpdateStateOptions{
	Hard: true,
})
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	log.Fatal(err)
}
```

The per-instance action routes act on exactly one instance and accept the director's action-specific options:

```go
// Stop one instance via the actions API (hard stop deletes the VM,
// keeps the persistent disk)
task, err := cli.Instances().StopInstance(ctx, deployment, "diego-cell", "uuid-1", &boshapi.StopInstanceOptions{
	SkipDrain: true,
	Hard:      true,
})
if err != nil {
	log.Fatal(err)
}

// Recreate one instance even if its agent is unresponsive
task, err = cli.Instances().RecreateInstance(ctx, deployment, "diego-cell", "uuid-1", &boshapi.RecreateInstanceOptions{
	IgnoreUnresponsiveAgent: true,
})
if err != nil {
	log.Fatal(err)
}
```

### Cloud Check (Scan and Resolve Problems)

```go
deployment := "cf"

// Scan for problems
scanTask, err := cli.CloudCheck().Scan(ctx, deployment)
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, scanTask.ID, nil)
if err != nil {
	log.Fatal(err)
}

// List discovered problems
problems, err := cli.CloudCheck().ListProblems(ctx, deployment)
if err != nil {
	log.Fatal(err)
}

for _, p := range problems {
	fmt.Printf("Problem #%d [%s]: %s\n", p.ID, p.Type, p.Description)
	for _, r := range p.Resolutions {
		fmt.Printf("  Resolution: %s (%s)\n", r.Name, r.Plan)
	}
}

// Recreate the VM for each problem that offers it, and leave the other
// problems alone. Choose resolutions by name, because the first one listed
// is usually "ignore". A nil value would ask the director for its automatic
// resolution, which for some problem types is also to ignore it.
resolutions := make(map[string]*string)
for _, p := range problems {
	for _, r := range p.Resolutions {
		if r.Name == "recreate_vm" {
			name := r.Name
			resolutions[fmt.Sprintf("%d", p.ID)] = &name
		}
	}
}

if len(resolutions) > 0 {
	resolveTask, err := cli.CloudCheck().ResolveProblems(ctx, deployment, &boshapi.ResolveProblemsRequest{
		Resolutions: resolutions,
	})
	if err != nil {
		log.Fatal(err)
	}

	_, err = cli.Tasks().PollUntilComplete(ctx, resolveTask.ID, nil)
	if err != nil {
		log.Fatal(err)
	}
}
```

### Monitor Tasks

```go
// List recent failed tasks of every type
tasks, err := cli.Tasks().List(ctx, &boshapi.TaskListOptions{
	State:   "error",
	Limit:   10,
	Verbose: 2,
})
if err != nil {
	log.Fatal(err)
}

for _, t := range tasks {
	fmt.Printf("Task #%d [%s]: %s\n", t.ID, t.State, t.Description)
}

// List tasks for a specific deployment
tasks, err = cli.Tasks().List(ctx, &boshapi.TaskListOptions{
	Deployment: "cf",
	Limit:      5,
})
if err != nil {
	log.Fatal(err)
}

// Get task output (debug, event, result, or cpi)
if len(tasks) > 0 {
	output, err := cli.Tasks().GetOutput(ctx, tasks[0].ID, &boshapi.TaskOutputOptions{
		Type: "event",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(output)
}

// Cancel a running task. The director serves the cancel on DELETE /task/42.
// A task that has already finished, or is already being canceled, comes
// back as a *TaskStateError naming its state rather than as a failure.
err = cli.Tasks().Cancel(ctx, 42)

var stateErr *boshapi.TaskStateError

switch {
case errors.As(err, &stateErr):
	fmt.Printf("Task #%d is already %s\n", stateErr.TaskID, stateErr.State)
case err != nil:
	log.Fatal(err)
}
```

### Upload Releases and Stemcells

```go
// Check if a stemcell upload is needed
needed, err := cli.StemcellUploads().CheckUploadNeeded(ctx, "bosh-aws-xen-hvm-ubuntu-jammy-go_agent", "1.200")
if err != nil {
	log.Fatal(err)
}

if needed {
	task, err := cli.Stemcells().Upload(ctx, &boshapi.UploadStemcellOptions{
		URL:  "https://bosh.io/d/stemcells/bosh-aws-xen-hvm-ubuntu-jammy-go_agent?v=1.200",
		SHA1: "abc123...",
	})
	if err != nil {
		log.Fatal(err)
	}

	_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
		Timeout: 15 * time.Minute,
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Upload a release from URL
task, err := cli.Releases().Upload(ctx, &boshapi.UploadReleaseOptions{
	URL:  "https://bosh.io/d/github.com/cloudfoundry/cf-networking-release?v=3.45.0",
	SHA1: "def456...",
})
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
	Timeout: 10 * time.Minute,
})
if err != nil {
	log.Fatal(err)
}
```

### Run Errands

```go
deployment := "cf"

// List available errands
errands, err := cli.Errands().List(ctx, deployment)
if err != nil {
	log.Fatal(err)
}

for _, e := range errands {
	fmt.Printf("  %s\n", e.Name)
}

// Run an errand with KeepAlive
task, err := cli.Errands().Run(ctx, deployment, "smoke-tests", &boshapi.RunErrandOptions{
	KeepAlive:   true,
	WhenChanged: true,
})
if err != nil {
	log.Fatal(err)
}

completed, err := cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
	Timeout: 20 * time.Minute,
})
if err != nil {
	log.Fatal(err)
}

// Get errand result output
output, err := cli.Tasks().GetOutput(ctx, completed.ID, &boshapi.TaskOutputOptions{
	Type: "result",
})
if err != nil {
	log.Fatal(err)
}

fmt.Println(output)
```

### Read VM, Errand, and SSH Output

Three task outputs are JSON in the director's own shape, and `ParseVMDetails`, `ParseErrandResults`, and `ParseSSHResults` decode them into typed values. Fetch the output with `Tasks().GetOutput` and the `result` type once the task is done:

```go
// Detailed VMs: the task output has one JSON object per line.
task, err := cli.VMs().ListDetailed(ctx, "cf")
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	log.Fatal(err)
}

output, err := cli.Tasks().GetOutput(ctx, task.ID, &boshapi.TaskOutputOptions{Type: "result"})
if err != nil {
	log.Fatal(err)
}

vms, err := boshapi.ParseVMDetails(output)
if err != nil {
	log.Fatal(err)
}

for _, vm := range vms {
	// Index, Active, and Vitals are nil when the director writes null.
	if vm.Index != nil {
		fmt.Printf("%s/%d (%s)\n", vm.JobName, *vm.Index, vm.ID)
	}
}
```

The director does not write `deployment_name` on every line, so set it from your own request when you need it. `ParseErrandResults` reads the output of an errand run in the same way, and it returns one `ErrandResult` per instance with the exit code, standard output, and standard error. `ParseSSHResults` reads the output of a finished `SSHClient().Setup` task and returns one `SSHResult` per instance, with the gateway user and host when the director names them. A decode error names the line, or the value and its byte offset, and says what to check.

### Cleanup Resources

```go
// Preview what would be cleaned up (dry run), with the options the cleanup uses
preview, err := cli.Cleanup().DryRun(ctx, &boshapi.CleanupDryRunOptions{
	RemoveAll:         true,
	KeepOrphanedDisks: true,
})
if err != nil {
	log.Fatal(err)
}

fmt.Printf("Cleanup preview:\n")
fmt.Printf("  Orphaned disks:     %d\n", len(preview.OrphanedDisks))
fmt.Printf("  Orphaned VMs:       %d\n", len(preview.OrphanedVMs))
fmt.Printf("  Releases:           %d\n", len(preview.Releases))
fmt.Printf("  Stemcells:          %d\n", len(preview.Stemcells))
fmt.Printf("  Compiled packages:  %d\n", len(preview.CompiledPackages))
fmt.Printf("  DNS blobs:          %d\n", len(preview.DNSBlobs))
fmt.Printf("  Exported releases:  %d\n", len(preview.ExportedReleases))

// Run cleanup, keeping orphaned disks
task, err := cli.Cleanup().Cleanup(ctx, &boshapi.CleanupRequest{
	Config: boshapi.CleanupConfig{
		RemoveAll:         true,
		KeepOrphanedDisks: true,
	},
})
if err != nil {
	log.Fatal(err)
}

_, err = cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	log.Fatal(err)
}
```

## Async Operations

Most mutating BOSH operations (deploy, delete, errand runs, etc.) are asynchronous. These methods return a `*Task` that you can poll to completion.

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

`PollUntilComplete` checks the task right away and then once per interval. A `done` task comes back with a nil error. A task that ends in `error`, `cancelled`, or `timeout` comes back together with a `*TaskError` that holds it. Polling never cancels the director task.

`PollOptions` fields:

- `Interval` -- how often to check task status after the first check; zero means 2 seconds

- `Timeout` -- how long to wait before returning a `*TaskWaitError` that wraps `context.DeadlineExceeded`; zero means only the context bounds the wait

### Context-Based Cancellation

Use Go contexts to set deadlines or cancel polling externally:

```go
ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
defer cancel()

completed, err := cli.Tasks().PollUntilComplete(ctx, task.ID, &boshapi.PollOptions{
	Interval: 5 * time.Second,
})
if err != nil {
	// A *TaskWaitError that wraps context.DeadlineExceeded if the 10-minute
	// deadline is reached. The task keeps running on the director.
	log.Fatal(err)
}
```

### Fire and Forget with Later Status Check

For operations where you do not need to wait immediately:

```go
// Start the operation
task, err := cli.Deployments().Deploy(ctx, manifest, nil)
if err != nil {
	log.Fatal(err)
}

fmt.Printf("Deployment started as task #%d\n", task.ID)

// ... do other work ...

// Check status later
current, err := cli.Tasks().Get(ctx, task.ID)
if err != nil {
	log.Fatal(err)
}

fmt.Printf("Task #%d is %s\n", current.ID, current.State)
```

### Task States

| State | Description |
|-------|-------------|
| `queued` | Task is waiting to be processed |
| `processing` | Task is currently running |
| `done` | Task completed successfully |
| `error` | Task completed with an error |
| `cancelling` | Task cancellation is in progress |
| `cancelled` | Task was canceled |
| `timeout` | The director timed the task out |

`done`, `error`, `cancelled`, and `timeout` are terminal. `PollUntilComplete` keeps polling on every other state, including one the client does not know.

## Error Handling

API errors from the BOSH Director are returned as `*boshapi.APIError` values with the HTTP status, the request method and path, and the director's numeric code and description. `IsNotFound` is true only when the director's JSON error body carries a not-found code; `IsRouteNotFound` reports the plain 404 the director sends for a route it does not serve. `IsUnauthorized` reports a token or credentials the director did not accept, which it answers with a plain 401. `IsForbidden` reports a request the director refused from a caller it knows, which is a 403 or a 401 with code 600000 (`ErrorCodeUnauthorizedToAccessDeployment`) for a valid token that lacks the scope a route needs:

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

### AuthError

A request that could not be authenticated is never sent, and its error is a `*boshapi.AuthError`. `Stage` says whether reading the director's `/info` (`discovery`) or asking UAA for a token (`token`) failed. The error names the director and the token URL, carries UAA's status, error code, and description when UAA answered, and unwraps to the cause, such as a `*TransportError` or an `x509.UnknownAuthorityError`. `ContextErr` is set when your own context had ended, and it is nil otherwise, including when the client's own timeout fired:

```go
var authErr *boshapi.AuthError
if errors.As(err, &authErr) {
	fmt.Printf("authentication failed at %s: %v\n", authErr.Stage, authErr)
}
```

### TaskError Extraction

When a task ends in `error`, `cancelled`, or `timeout`, `PollUntilComplete` returns the final task together with a `*TaskError` that holds it, so you can inspect the task details:

```go
completed, err := cli.Tasks().PollUntilComplete(ctx, task.ID, nil)
if err != nil {
	var taskErr *boshapi.TaskError
	if errors.As(err, &taskErr) {
		fmt.Printf("Task #%d failed with result: %s\n", taskErr.Task.ID, taskErr.Task.Result)

		// Get the detailed debug output
		output, _ := cli.Tasks().GetOutput(ctx, taskErr.Task.ID, &boshapi.TaskOutputOptions{
			Type: "debug",
		})
		fmt.Println(output)
	}
}
```

### TaskWaitError Extraction

When the context ends, the poll `Timeout` passes, or a check of the task fails, `PollUntilComplete` returns a `*TaskWaitError` with the task ID and the last state it read. It unwraps to the cause, so `errors.Is(err, context.DeadlineExceeded)` and `errors.As` to a `*TransportError` or `*APIError` work. The task was not canceled and may still be running:

```go
_, err := cli.Tasks().PollUntilComplete(ctx, task.ID, nil)

var waitErr *boshapi.TaskWaitError
if errors.As(err, &waitErr) {
	fmt.Printf("Task #%d is still %s; check it later with Tasks().Get\n",
		waitErr.TaskID, waitErr.LastState)
}
```

### APIError Type Assertion

For fine-grained error handling, unwrap the `*APIError` directly:

```go
_, err := cli.Deployments().Get(ctx, "nonexistent")
if err != nil {
	var apiErr *boshapi.APIError
	if errors.As(err, &apiErr) {
		fmt.Printf("%s %s answered HTTP %d, code %d: %s\n",
			apiErr.Method, apiErr.Path, apiErr.StatusCode, apiErr.Code, apiErr.Description)
	}
}
```

### API Error Codes

| Constant | Code | Description |
|----------|------|-------------|
| `ErrorCodeTaskNotFound` | 10000 | Task not found |
| `ErrorCodeUserNotFound` | 20000 | User not found |
| `ErrorCodeDeploymentNotFound` | 70000 | Deployment not found |
| `ErrorCodeInstanceNotFound` | 70001 | Instance not found |
| `ErrorCodeBadConfigRequest` | 440010 | A required config field is missing |
| `ErrorCodeUnauthorizedToAccessDeployment` | 600000 | A valid token lacks the scope that the route needs |

### Client-Side Errors

| Sentinel | Meaning |
|----------|---------|
| `ErrConfigRequired` | Config struct was nil |
| `ErrDirectorURLRequired` | DirectorURL field was empty |
| `ErrNoUAAEndpoint` | The director's `/info` names UAA but gives no URL for it |
| `ErrInvalidAuthConfig` | `Config.Auth` is unknown, a pair of credentials has only one half set, or `AuthDiscover` lacks client credentials or has other credentials set |
| `ErrStaticTokenCannotRefresh` | Static token cannot be refreshed |
| `ErrNotFound` | Matched through `errors.Is` by `*ConfigNotFoundError`, `*EventNotFoundError`, `*InstanceNotFoundError`, and `*ReleaseJobNotFoundError`. An `*APIError` does not match it, so test for both kinds of not-found answer with `boshapi.IsNotFound(err)` |
| `ErrRecreateVMsCreatedBeforeRequiresRecreate` | `DeployOptions.RecreateVMsCreatedBefore` is set without `Recreate` |
| `ErrRecreateVMsCreatedBeforeRequiresRecreateState` | `UpdateStateOptions.RecreateVMsCreatedBefore` is set with a state other than `recreate` |
| `ErrRecreateVMsCreatedBeforeJobLevelOnly` | `RecreateVMsCreatedBefore` is used with a per-instance state change, which the director accepts only for a whole job |
| `ErrDiskNameRequired` | A dynamic disk operation got an empty disk name |
| `ErrProvideRequestRequired` | `DynamicDisks().Provide` got a nil request |
| `ErrCreateRequestRequired` | `DynamicDisks().Create` got a nil request |
| `ErrAttachRequestRequired` | `DynamicDisks().Attach` got a nil request |
| `ErrInstanceIDRequired` | A dynamic disk operation that targets an instance got an empty instance ID |
| `ErrDiskPoolNameRequired` | A dynamic disk operation got an empty disk pool name |
| `ErrDiskSizeInvalid` | A dynamic disk operation got a disk size below 1 |
| `ErrDeploymentNameRequired` | `DynamicDisks().Create` got an empty deployment name |
| `ErrAZRequired` | `DynamicDisks().Create` got an empty availability zone |
| `ErrBlobstoreIDRequired` | `Resources().Download` or `Packages().DownloadBlob` got an empty blobstore ID |
| `ErrJobSelectorRequired` | `Releases().GetJob` got an empty release name, job name, or fingerprint |
| `ErrCancelSelectorRequired` | `Tasks().CancelMatching` got a nil request, or one that selects no state, type, or deployment |
| `ErrLogFilterInvalid` | `Instances().FetchLogs` got a filter that holds whitespace or a comma, which the director would split in two |
| `ErrEventFieldRequired` | `Events().Create` got a nil request, or one without an action, object type, or object name |
| `ErrAttachDiskOptionsInvalid` | `Disks().AttachDisk` got nil options, or options without a disk CID, deployment, job, or instance ID |
| `ErrResolutionsRequired` | `CloudCheck().ResolveProblems` got a nil request or no resolutions |
| `ErrUploadFileInvalid` | `Releases().UploadFile` or `Stemcells().UploadFile` got no options, no reader, or a size that is not above zero |
| `ErrUploadLocationRequired` | `Releases().Upload` or `Stemcells().Upload` got no options or an empty URL |
| `ErrExportRequestRequired` | `Releases().ExportRelease` got a nil request |
| `ErrDeploymentsRequired` | `DeploymentConfigs().List` got nil options or no deployment names |
| `ErrConfigIDInvalid` | `Configs().Get` or `Delete` got an ID that is not a decimal integer |
| `ErrPathSegmentInvalid` | A name or ID that goes into a request path is empty, `.`, or `..` |
| `ErrInvalidCACert` | `Config.CACert` is neither PEM text with a certificate nor the path of a readable PEM file |
| `ErrResurrectionFieldMissing` | The director's answer to `Resurrection().Get` has no `resurrection` field |
| `ErrInvalidDirectorURL` | `Config.DirectorURL` cannot be parsed, names no host, has a scheme other than `http` or `https`, or has a path, a query, or a fragment |
| `ErrInvalidHTTPConfig` | `Config.HTTPClient` is set together with `CACert` or `SkipTLSVerify`, or `MaxResponseBytes` is negative |
| `ErrOutputRangeInvalid` | `Tasks().GetOutputRange` got a negative `from`, or a `to` below `from` |
| `ErrContentRangeInvalid` | The director answered `Tasks().GetOutputRange` with a partial response whose `Content-Range` cannot be trusted |
| `ErrEventIDInvalid` | `Events().Get` got an ID that is not a decimal integer |
| `ErrScanAndFixInstancesRequired` | `CloudCheck().ScanAndFix` got a nil request, no jobs, or a job with no instances |
| `ErrLinkRequestRequired` | `Links().Create` got a nil request |
| `ErrLinkAddressOptionsRequired` | `Links().GetAddress` got nil options |
| `ErrSSHRequestRequired` | `SSHClient().Setup` or `Cleanup` got a nil request |
| `ErrNewStateRequired` | `Instances().UpdateState` got nil options or an empty `NewState` |
| `ErrTaskStateMissing` | A task check during `PollUntilComplete` answered without a state |

`ConfigConflictError` is a type and not a sentinel. `Configs().Create` returns it when `ExpectedLatestID` is set and the newest version the director holds has a different ID.

## Retries and Idempotency

The client resends a request only when sending it again cannot repeat a side effect on the director. Each call falls into one of four classes, and each class has its own rule. Backoff is exponential, it stops as soon as the request's context ends, and a `Retry-After` header on a 429 or 503 is honored up to `RetryWaitMax`.

`RetryMax` is the number of retries after the first attempt. It is 0 unless you set it, and 0 means that each request is sent once and never retried. A value of 3 suits most directors, and the convenience constructors use it.

| Class | Calls | Automatic retry | What the caller does |
|-------|-------|-----------------|----------------------|
| Reads | `GET` and `HEAD`, including `GetInfo`, lists, task polls, task output, resource downloads, and package blob downloads (`Resources().Download` and `Packages().DownloadBlob`) | Up to `RetryMax` times on dial errors, connection resets, timeouts, and HTTP 429, 502, 503, and 504, with backoff that ends when the context ends | Nothing |
| Task-creating reads | The three GETs that create a director task, which are `VMs().ListDetailed`, `Instances().ListDetailed`, and `Instances().FetchLogs` | The mutation rule, because a resend can leave a duplicate task on the director's workers | A lost answer is an unknown outcome. The read is safe to ask again, though the first request may have left a task running |
| Mutations | Deploy, delete deployment, job-state changes, uploads, errand runs, SSH setup and cleanup, orphan cleanup, config create and delete, and task cancel | Only when the request provably never left the client, which means a dial failure, a DNS failure, or a TLS handshake failure before any header was written. A 401 also gets one resend after the token is refreshed | Never resend blindly. When the outcome is unknown, look for the result first, as the next section describes |
| Token requests to UAA | `POST /oauth/token` with client credentials | Up to `RetryMax` times on dial errors, timeouts, connection resets, EOF, and 5xx answers, because a token grant has no side effects, so a resend after UAA already read the request only mints a second token | Nothing |

Each of the three task-creating reads goes out on a connection of its own, because Go's HTTP client would otherwise resend a GET that failed on a reused connection.

Every method that carried a UAA token is sent once more after a 401, once the token it carried is replaced. The director rejects an unauthenticated request before it creates a task, so that resend is safe. The resend keeps the request's context ID and retry rules. A request sent with HTTP Basic or a static `AccessToken` is not resent.

Downloads (`Resources().Download` and `Packages().DownloadBlob`) are plain reads, so an answer that arrives before the body, such as a 503, is retried like any other read. `HTTPTimeout` bounds the wait for the director's answer but not the transfer, so the context you pass bounds the body read, and when it ends the next `Read` fails. Once `Download` has returned, you hold the body and nothing is retried. A `Read` that fails midway returns the error with the number of bytes received, and you start the download again from the beginning. Close the body when you are done.

The client does not resend a read whose successful answer breaks off while the body is arriving. The call returns a `*boshapi.TransportError`, or the `Read` returns the error if it is a download, and you can safely make the call again.

Other 4xx answers, HTTP 500, certificate verification failures, and requests whose context has ended are never retried.

To send one request exactly once whatever its method, mark its context:

```go
ctx = boshapi.WithoutRetries(ctx)
```

### Lost Answers

A request that gets no answer returns a `*boshapi.TransportError`. It carries the method, the path, the context ID, whether the HTTP client's own timeout fired, and how many attempts were made. Its `Sent` field is true when the request headers were handed to the connection on some attempt, so the director may have received the request. It can also be true when the flush failed and nothing arrived, and false means the director cannot have received the request. When the caller's context ended first, it carries that context error, and when a retry was cut short, it carries the director's last answer. It unwraps to the underlying error, which names the director URL.

`boshapi.IsOutcomeUnknown(err)` is true when a mutation may have reached the director without a usable answer. The client counts the three task-creating reads as mutations, because each one starts a task. The function is true in four cases.

- A `*TransportError` on a mutation whose headers were handed to the connection, so the director may have received the request, because the connection failed or timed out before an answer came. It is false when `BodyCutShort` is set, because a streamed body that ended early never gave the director a whole request.

- An `*APIError` with status 502 or 504 on a mutation, because a gateway answered and the director may already have accepted the request.

- A `*RedirectError` on a mutation, because the director redirected a task-creating request to a location that holds no task ID.

- A `*TaskAnswerError`, because the director answered a task-creating request with something other than its redirect to a task.

The client never resends such a request. For a deploy, a deployment delete, an instance state change, or an errand run, give each request its own context ID, and when the outcome is unknown, list the tasks that carry the ID before you try again:

```go
id := "deploy-cf-20261005"

task, err := cli.Deployments().Deploy(boshapi.WithContextID(ctx, id), manifest, nil)
if boshapi.IsOutcomeUnknown(err) {
	// The director may have started a task. Look for it before deploying again.
	tasks, listErr := cli.Tasks().List(ctx, &boshapi.TaskListOptions{
		ContextID: id,
		Verbose:   2,
	})
	if listErr != nil {
		log.Fatalf("Deploy outcome unknown, and the lookup failed: %v", listErr)
	}

	fmt.Printf("Tasks that carry %s: %d\n", id, len(tasks))
}
```

Every other call leaves nothing to look up by context ID, even when it starts a task. That is true of uploads, snapshots, cloud checks, SSH setups, log fetches, detailed listings, cleanups, and disk operations. After a lost answer, check what the call would have changed, and compare the recent tasks by description and time, listing them with `Verbose: 2`. [Operation Tracking](#operation-tracking) describes context IDs in more detail.

**Configuration:**

```go
cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     5,                    // up to 5 retries
	RetryWaitMin: 1 * time.Second,      // initial backoff
	RetryWaitMax: 30 * time.Second,     // max backoff
})
```

## Logging and Debugging

Implement the `boshapi.Logger` interface to receive structured log output:

```go
type Logger interface {
	Debug(msg string, fields map[string]interface{})
	Info(msg string, fields map[string]interface{})
	Warn(msg string, fields map[string]interface{})
	Error(msg string, fields map[string]interface{})
}
```

**Example implementation:**

```go
type myLogger struct{}

func (l *myLogger) Debug(msg string, fields map[string]interface{}) {
	log.Printf("[DEBUG] %s %v", msg, fields)
}
func (l *myLogger) Info(msg string, fields map[string]interface{}) {
	log.Printf("[INFO]  %s %v", msg, fields)
}
func (l *myLogger) Warn(msg string, fields map[string]interface{}) {
	log.Printf("[WARN]  %s %v", msg, fields)
}
func (l *myLogger) Error(msg string, fields map[string]interface{}) {
	log.Printf("[ERROR] %s %v", msg, fields)
}

cli, err := boshclient.New(ctx, &boshapi.Config{
	DirectorURL:  "https://bosh.example.com:25555",
	ClientID:     "admin",
	ClientSecret: "admin-secret",
	RetryMax:     3,
	Logger:       &myLogger{},
	Debug:        true, // also log each request and response
})
```

A `Logger` receives warnings, and debug messages about authentication discovery and UAA token requests, whether or not `Debug` is set. `Debug` adds a message for each HTTP request and response, and it does nothing without a `Logger`. A request message holds the method, the URL, and the headers, with `Authorization` redacted, but not the body. A response message holds the status code, the headers, and the body size, and it holds the body itself when that is under 1000 bytes. A download's response message has no body or size. The client hides `Set-Cookie` and the credentials that the request carried, but a logged body can hold other secrets, such as those in a config, so treat debug logs as sensitive.

## Examples

Three example programs are included in the `examples/` directory:

- **[basic](examples/basic/main.go)** prints the director's name, UUID, version, and CPI, and then lists the names of its deployments.

- **[deployments](examples/deployments/main.go)** prints, for each deployment, its releases, its stemcells, and its instances with their AZ and IP addresses.

- **[tasks](examples/tasks/main.go)** lists the ten most recent tasks that the director shows at verbosity 1, and it prints the first 500 characters of the newest one's event output.

Run an example with:

```bash
make run-example EXAMPLE=basic
```

Set the `BOSH_DIRECTOR_URL`, `BOSH_CLIENT`, and `BOSH_CLIENT_SECRET` environment variables before running. When a private CA signed the director's certificate, also set `BOSH_CA_CERT` to the PEM text of that CA. Setting `BOSH_SKIP_TLS_VERIFY` to `true` turns certificate verification off instead, which is only for development.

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
├── internal/           # Not importable by consumers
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

The `internal/` directory contains the concrete implementations and is not importable by external consumers. All public API surface is in `pkg/boshapi` (types and interfaces) and `pkg/boshclient` (constructors).

## License

MIT License -- see [LICENSE](LICENSE) for details.

Copyright (c) 2026 FiveTwenty Inc.
