# Security Policy

## Supported Versions

Security fixes are released for the latest minor version.

| Version        | Supported          |
| -------------- | ------------------ |
| latest release | :white_check_mark: |
| older releases | :x:                |

## Reporting a Vulnerability

We take security bugs seriously. We appreciate your efforts to responsibly disclose your findings, and will make every effort to acknowledge your contributions.

### How to Report

**Please do not report security vulnerabilities through public GitHub issues.**

Instead, report them privately through GitHub Security Advisories:
[**Report a vulnerability**](https://github.com/tentens-tech/proxysql-exporter/security/advisories/new)
(the "Security" tab of the repository, then "Report a vulnerability").

Please include the following information in your report:

- **Type of issue** (e.g., denial of service, information disclosure, privilege escalation)
- **Full paths of source file(s)** related to the manifestation of the issue
- **Location of the affected source code** (tag/branch/commit or direct URL)
- **Any special configuration required** to reproduce the issue (environment variables, ProxySQL configuration)
- **Step-by-step instructions** to reproduce the issue
- **Proof-of-concept or exploit code** (if possible)
- **Impact of the issue**, including how an attacker might exploit the issue

### What to Expect

- **Acknowledgment**: We will acknowledge receipt of your vulnerability report within 48 hours.
- **Communication**: We will keep you informed about our progress throughout the process.
- **Resolution**: We aim to resolve critical issues within 90 days of the initial report.
- **Credit**: If you would like, we will credit you in any public disclosure of the vulnerability.

## Verifying Releases

Every release image is built by the [release workflow](.github/workflows/release.yml) and published to
`ghcr.io/tentens-tech/proxysql-exporter`. Images are signed with [cosign](https://github.com/sigstore/cosign)
using keyless signing (Sigstore, GitHub OIDC identity), so there is no key to manage.

### Image signature

Signatures are stored in the Sigstore bundle format and need cosign v3 or newer. Older versions report
`no signatures found`.

```sh
cosign verify ghcr.io/tentens-tech/proxysql-exporter:v1.3.0 \
  --certificate-identity-regexp '^https://github.com/tentens-tech/proxysql-exporter/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Replace `v1.3.0` with the tag you run. For reproducible deployments, pin the image by digest
(`ghcr.io/tentens-tech/proxysql-exporter@sha256:...`).

### Build provenance

Images and release binaries have a GitHub build provenance attestation:

```sh
gh attestation verify oci://ghcr.io/tentens-tech/proxysql-exporter:v1.3.0 --repo tentens-tech/proxysql-exporter
gh attestation verify proxysql-exporter_v1.3.0_linux_amd64.tar.gz --repo tentens-tech/proxysql-exporter
```

The images also carry the BuildKit provenance attestation (`mode=max`).

### SBOM

Images are published with an SPDX SBOM attached as an OCI attestation. Inspect it with:

```sh
docker buildx imagetools inspect ghcr.io/tentens-tech/proxysql-exporter:v1.3.0 \
  --format '{{ json .SBOM }}'
```

### Binary checksums

Release binaries come with a `checksums.txt` file:

```sh
sha256sum --check --ignore-missing checksums.txt
```

## Security Considerations

### ProxySQL credentials

- `MYSQL_DSN` holds the password of a ProxySQL admin user. Pass it from a secret, not in a command line or an image.
  The exporter never logs the DSN, also not when it is invalid.
- ProxySQL has no read-only admin user that the exporter can use (`admin-stats_credentials` users can't read
  `runtime_mysql_replication_hostgroups`), so the exporter's user can change the ProxySQL configuration. Use a
  dedicated user with a strong password, and reach the admin interface over localhost (sidecar) or the cluster
  network only.
- The exporter only runs `SELECT` statements. The only configuration that ends up in SQL are the query digest
  patterns; they are always passed as escaped string literals and are covered by fuzz tests.

### HTTP Endpoint

`/metrics` and `/health` are served on `METRICS_PORT` (default `9032`) without authentication or TLS.
`/metrics` exposes the digest texts of the most executed queries, which contain table and column names (the values
are replaced with `?` by ProxySQL).

- Don't expose the port outside the cluster; use Kubernetes network policies to restrict access.
- Bind it to localhost (`LISTEN_ADDRESS=127.0.0.1`) when only a local scraper needs it.
- Use `EXCLUDE_QUERY_PATTERN` to hide digests you don't want to export.

## Security Best Practices

### For Operators

1. **Keep Updated**: Regularly update to the latest version
2. **Verify Images**: Verify the cosign signature and pin images by digest
3. **Network Policies**: Restrict access to the metrics port
4. **Least Privilege**: Run as non-root with `readOnlyRootFilesystem`, `allowPrivilegeEscalation: false` and dropped capabilities
   (the published image already runs as UID `1010` and writes nothing to disk)

### For Contributors

1. **Dependency Scanning**: Dependabot and dependency review keep dependencies up to date
2. **Code Review**: All changes require code review before merging
3. **Security Testing**: Include security-focused tests for new features
4. **Static Analysis**: golangci-lint (with gosec), govulncheck, CodeQL and Trivy run as part of CI

## Security Updates

Security updates will be released as patch versions and announced via:

- GitHub Security Advisories
- Release notes

## Attribution

We would like to thank the following individuals for responsibly disclosing security issues:

*None yet - be the first!*
