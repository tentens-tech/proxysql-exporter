# Contributing to proxysql-exporter

Thank you for your interest in contributing to proxysql-exporter! This document provides guidelines and instructions for contributing.

## Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Development Setup](#development-setup)
- [Making Changes](#making-changes)
- [Testing](#testing)
- [Submitting Changes](#submitting-changes)
- [Releases](#releases)
- [Style Guidelines](#style-guidelines)
- [Project Structure](#project-structure)
- [Community](#community)

## Code of Conduct

This project and everyone participating in it is governed by our [Code of Conduct](CODE_OF_CONDUCT.md). By participating, you are expected to uphold this code.

## Getting Started

### Prerequisites

- Go (the version from [go.mod](go.mod))
- Docker (for the image and the end-to-end tests)
- [golangci-lint](https://golangci-lint.run/) v2
- Linux or macOS

### Fork and Clone

```bash
# Fork the repository on GitHub, then clone your fork
git clone https://github.com/YOUR_USERNAME/proxysql-exporter.git
cd proxysql-exporter

# Add upstream remote
git remote add upstream https://github.com/tentens-tech/proxysql-exporter.git
```

## Development Setup

### Install Dependencies

```bash
# Download Go modules
go mod download

# Optional: install the pre-commit hooks
pre-commit install
```

### Build the Project

```bash
# Build the Docker image
make docker-build

# Or build the binary
go build -o proxysql-exporter .
```

### Run Locally

```bash
# ProxySQL and MariaDB to collect from, see examples/docker-compose.yaml
docker compose -f examples/docker-compose.yaml up -d mariadb proxysql client
MYSQL_DSN='radmin:radmin@tcp(127.0.0.1:6032)/stats' DEBUG=1 go run .

# in another shell
curl -s localhost:9032/metrics | grep ^proxysql_
```

## Making Changes

### Branch Naming

Use descriptive branch names:

- `feature/add-memory-metrics`
- `fix/digest-label-escaping`
- `docs/update-metrics-list`
- `refactor/cleanup-collector`

### Commit Messages

Follow the conventional commits specification:

```text
type(scope): short description

Longer description if needed.

Fixes #123
```

Types:

- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation changes
- `refactor`: Code refactoring
- `test`: Adding or updating tests
- `chore`: Maintenance tasks

### Adding Options

When you add an environment variable or a metric:

1. Document it in the [README](README.md)
2. Cover it with a unit or e2e test
3. Keep it backwards compatible, or describe the migration in the pull request. Renaming a metric or a label
   breaks dashboards and alerts: add the new one next to the old one instead

### Adding a Collector

A collector reads one ProxySQL statistics table. Add a file to `pkg/collector/` with the query and a `newTable` call
that lists the label columns and then the value columns in the order of the query, register it in `main.go` and add
the metrics to the README. The e2e tests run it against a real ProxySQL.

## Testing

### Unit Tests

```bash
make test

# Run tests for a specific package
go test -race -v ./pkg/collector/...
```

### Fuzz Tests

Fuzz tests cover the query digest filters, the only user input that ends up in an SQL statement.
CI runs each one for 30 seconds:

```bash
make fuzz                 # every fuzz test, 30s each
make fuzz FUZZTIME=5m     # longer
```

A failing input is saved under `testdata/fuzz/` of the package; commit it with the fix so it stays a regression test.

### End-to-end Tests

The e2e tests run the real image in Docker the way it runs in production (read-only root filesystem, non-root user,
no capabilities) against a real ProxySQL with a MariaDB backend:

```bash
make e2e
```

## Submitting Changes

### Before Submitting

1. Ensure all tests pass:

   ```bash
   make test
   make e2e
   ```

2. Run linting and the vulnerability check:

   ```bash
   make lint
   make vuln
   gofmt -l .
   go mod tidy
   ```

3. Check for uncommitted changes:

   ```bash
   git status
   ```

### Pull Request Process

1. Update documentation if needed
2. Add tests for new functionality
3. Ensure the CI pipeline passes (the required check is "CI Result")
4. Request review from maintainers
5. Address review feedback
6. Once approved, a maintainer will merge your PR

### Pull Request Checklist

- [ ] Tests pass locally
- [ ] Code follows style guidelines
- [ ] Documentation updated (if applicable)
- [ ] Behavior changes are described in the PR

## Releases

Releases are made by maintainers. Pushing a `vX.Y.Z` tag runs the [release workflow](.github/workflows/release.yml), which:

- runs the unit tests;
- builds linux/amd64 and linux/arm64 binaries and attaches them with `checksums.txt` to a GitHub release;
- pushes a multi-arch image to `ghcr.io/tentens-tech/proxysql-exporter` tagged `vX.Y.Z`, `vX.Y` and `latest`
  (`latest` only for non-prerelease tags);
- attaches an SBOM and provenance attestations, and signs the image with cosign (keyless).

```bash
git tag -s vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

Tags with a suffix, such as `v1.2.0-rc.1`, are published as prereleases.

## Style Guidelines

### Go Code

- Follow the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- Use `gofmt` for formatting
- Keep functions focused and small
- Add comments for exported functions and types
- Log with logrus, like the existing code

### Documentation

- Use clear, concise language
- Include examples where helpful
- Keep the README up to date

### GitHub Actions

- Pin every action by full commit SHA with a version comment, Dependabot keeps them updated
- Give every workflow and job the least permissions it needs

## Project Structure

```text
proxysql-exporter/
├── main.go             # Entry point: configuration, HTTP server, shutdown
├── deployment/docker/  # Dockerfile
├── examples/           # docker compose playground and Kubernetes sidecar
├── pkg/
│   ├── collector/      # One collector per ProxySQL statistics table
│   ├── config/         # Environment variables
│   └── exporter/       # Collection loop, self metrics, HTTP handler
└── test/e2e/           # End-to-end tests in Docker
```

## Community

### Getting Help

- Open a [GitHub Issue](https://github.com/tentens-tech/proxysql-exporter/issues)
- Check existing issues
- Review the [documentation](README.md)

### Reporting Bugs

Use the [bug report template](.github/ISSUE_TEMPLATE/bug_report.md) and include:

- Steps to reproduce
- Expected vs actual behavior
- Environment details
- Relevant logs

Report security vulnerabilities privately, see [SECURITY.md](SECURITY.md).

### Requesting Features

Use the [feature request template](.github/ISSUE_TEMPLATE/feature_request.md) and describe:

- The problem you're trying to solve
- Your proposed solution
- Alternative approaches considered

## License

By contributing to this project, you agree that your contributions will be licensed under the Apache License 2.0.

---

Thank you for contributing!
