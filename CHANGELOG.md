# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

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
