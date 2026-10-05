# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

The minor version number tracks the BOSH Director API version; the patch version is boshapi's own. A patch release may include breaking API changes while the module version is 0.x.

## [Unreleased]

## [0.283.4] - 2026-09-03

### Added

- `boshapi.ErrDirectorInfoRequest`, returned (wrapped, matchable with `errors.Is`) when the Director's `/info` endpoint used for UAA discovery responds with a non-200 status.

### Changed

- Raised the Go floor to `go 1.27.1`; `README` now says "Requires Go 1.27.1 or later."

- All caller-supplied URL path segments are now percent-encoded with `url.PathEscape` before the request is built, and `buildURL` preserves the escaped form, fixing cases where a name containing `/`, a space, or `%` produced a wrong path; reserved characters such as `*` are encoded too, so the all-jobs wildcard is sent on the wire as `%2A`, which the director decodes back to `*`, and a name supplied already percent-encoded is encoded again, matching prior behavior.

- Cleared all golangci-lint findings across source, tests, and examples; `.golangci.yml` now sets `issues.max-same-issues: 0` and `issues.max-issues-per-linter: 0` so the default run reports every finding, with forbidigo excluded under `examples/` because printing is the point of an example.

## [0.283.3] - 2026-09-03

Tracks the BOSH Director API as of director v283.1.8.

### Added

- `DynamicDisksClient.List`, returning the dynamic disks known to the
  director via `GET /dynamic_disks` (director v283.1.2+)

- `DynamicDisksClient.Create`, creating a dynamic disk in a deployment's
  availability zone without attaching it, via the new
  `CreateDynamicDiskRequest` type (director v283.1.2+)

- `DynamicDisksClient.Attach`, attaching an existing dynamic disk to an
  instance via the new `AttachDynamicDiskRequest` type (director
  v283.1.2+)

- `DynamicDisk` type describing a dynamic disk as returned by `List`

- Sentinel errors `ErrCreateRequestRequired`, `ErrAttachRequestRequired`,
  `ErrDeploymentNameRequired`, and `ErrAZRequired` for client-side
  validation of the new `Create` and `Attach` requests

### Changed

- Bumped `github.com/stretchr/testify` from v1.11.1 to v1.12.1; indirect
  modules were refreshed accordingly, replacing `gopkg.in/yaml.v3` with
  `go.yaml.in/yaml/v3` and dropping the now-unused `go-spew` and
  `go-difflib` indirect dependencies

- `make deps-update` now runs `go get -u -t ./...` so test-only
  dependencies, such as `testify`, are included in dependency upgrades

## [0.283.2] - 2026-07-16

### Added

- `ForceLatestVariables` option on `DeployOptions`, mapping to the
  `force_latest_variables` query parameter on `POST /deployments`

- Per-instance action methods on `InstancesClient` — `StopInstance`,
  `StartInstance`, `RestartInstance`, and `RecreateInstance` — covering
  `POST /deployments/{deployment}/instance_groups/{group}/{id}/actions/*`
  with the action-specific options (`skip_drain`, `hard`,
  `ignore_unresponsive_agent`)

- Client-side validation of required fields on `DynamicDisksClient.Provide`
  (`instance_id`, `disk_name`, `disk_pool_name`, `disk_size` at least 1),
  mirroring the director's constraints, with new sentinel errors
  `ErrProvideRequestRequired`, `ErrInstanceIDRequired`,
  `ErrDiskPoolNameRequired`, and `ErrDiskSizeInvalid`

## [0.283.1] - 2026-07-16

First tagged release. Tracks the BOSH Director API as of director v283.1.0.

### Added

- Initial release of the BOSH Director API Go client library

- Support for all 31 BOSH Director API resource groups

- OAuth2 client credentials authentication via UAA

- HTTP Basic Authentication support

- Automatic UAA endpoint discovery from Director /info

- Async task polling with configurable interval and timeout

- YAML body support for deployment manifests and config uploads

- Task redirect handling (302 -> task ID extraction)

- Retry logic with configurable max retries and backoff

- TLS configuration with optional CA certificate

- X-Bosh-Context-Id header support for tracking related operations

- Example programs for basic usage, deployments, and tasks

- `DynamicDisksClient` with `Provide`, `Detach`, and `Delete` operations for
  the `/dynamic_disks` endpoints introduced in director v283.0.0

- `RecreateVMsCreatedBefore` option on `DeployOptions` and
  `UpdateStateOptions`, mapping to the `recreate_vms_created_before` query
  parameter (director v283.0.0+) with client-side RFC 3339 and
  recreate-state validation

- `InstancesClient.UpdateJobState` for job-level state changes
  (`PUT /deployments/{deployment}/jobs/{job}`, job may be `*`), the only
  route that accepts `recreate_vms_created_before`

- `PutYAML` HTTP helper for YAML `PUT` requests with query parameters

### Fixed

Relative to earlier untagged commits on `main`:

- `DeploymentsClient.Deploy` now transmits `DeployOptions` as query
  parameters; previously all deploy options were silently ignored

- `InstancesClient.UpdateState` (and `Stop`/`Start`/`Restart`/`Recreate`) now
  send state-change options as query parameters with an empty YAML body, as
  the director expects; previously options were sent as a JSON body that the
  director interpreted as a deployment manifest

- `UpdateStateOptions.Hard` with state `stopped` now translates to state
  `detached` (hard stop) instead of being ignored
