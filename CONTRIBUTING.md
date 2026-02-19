# Contributing

## Development Setup

```bash
git clone https://github.com/fivetwenty-io/boshapi.git
cd boshapi
make setup
```

## Running Tests

```bash
make test          # Run all tests
make test-race     # Run tests with race detection
make coverage      # Generate coverage report
```

## Code Quality

```bash
make lint          # Run fmt + vet
make golangci      # Run golangci-lint
make check         # Run lint + vet + staticcheck + test
```

## Project Structure

- `pkg/boshapi/` - Public types and interfaces (importable by consumers)

- `pkg/boshclient/` - Public constructor (`boshclient.New`)

- `internal/client/` - Concrete implementation of all resource clients

- `internal/auth/` - UAA token management

- `internal/http/` - HTTP client with retry, auth, YAML support

- `internal/constants/` - Shared constants

- `examples/` - Example programs

## Adding a New Resource Client

1. Define types in `pkg/boshapi/<resource>.go`

2. Define the client interface in `pkg/boshapi/resource_clients.go`

3. Add the accessor method to the appropriate composite interface in `pkg/boshapi/client.go`

4. Implement the client in `internal/client/<resource>.go`

5. Wire it in `internal/client/client.go` (`initializeResourceClients`)

6. Add tests in `internal/client/<resource>_test.go`

## Commit Messages

- Use imperative mood (e.g., "Add deployment client" not "Added deployment client")

- Keep subject line under 50 characters

- Wrap body at 72 characters
