---
name: Bug Report
about: Create a report to help us improve proxysql-exporter
title: '[BUG] '
labels: bug
assignees: ''
---

## Bug Description

A clear and concise description of what the bug is.

## Steps to Reproduce

1. Run proxysql-exporter with the environment '...'
2. Run these queries through ProxySQL '...'
3. Observe '...'
4. See error

## Expected Behavior

A clear and concise description of what you expected to happen.

## Actual Behavior

A clear and concise description of what actually happened.

## Environment Information

- **proxysql-exporter Version**: [image tag or commit]
- **ProxySQL Version**: [e.g., 2.7.3, 3.0.13]
- **Runtime**: [e.g., Kubernetes 1.31, Docker 27, bare Linux]
- **Architecture**: [e.g., amd64, arm64]

## Configuration

Include the environment variables you run proxysql-exporter with (remove the password from `MYSQL_DSN`):

```text
MYSQL_DSN=user:***@tcp(127.0.0.1:6032)/stats
```

## Metrics

The relevant lines of `/metrics`, if any:

```text
proxysql_up 1
```

## Logs

Include relevant logs (run with `DEBUG=1` if possible):

```text
Paste logs here
```

## Additional Context

Add any other context about the problem here, such as the ProxySQL hostgroup configuration.

## Checklist

- [ ] I have searched existing issues to ensure this is not a duplicate
- [ ] I have included the configuration and logs
- [ ] I have sanitized any sensitive information
