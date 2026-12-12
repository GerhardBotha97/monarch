# Security Policy

## Supported versions

| Version | Supported |
| --- | --- |
| 0.1.x | Yes |
| Older / unreleased snapshots | No |

## Reporting a vulnerability

Please **do not open a public issue** for a security problem.

Use GitHub's private vulnerability reporting:

1. Open the repository's **Security** tab.
2. Choose **Report a vulnerability**.
3. Include the affected version or commit, reproduction steps, impact and any suggested fix.

If private reporting is unavailable, contact the maintainer directly through GitHub
([@GerhardBotha97](https://github.com/GerhardBotha97)).

Never include real API keys, customer data, production credentials or unredacted secrets in a
report. Replace them with placeholders.

We aim to acknowledge reports within **3 business days** and provide a remediation plan within
**10 business days**.

## Scope and known boundaries

- Monarch is a **public preview / lab control plane**, not production-ready. See the repository
  README for the current limitations.
- The optional lab profile intentionally mounts the Docker socket and runs intentionally vulnerable
  OWASP Juice Shop. That isolation is a lab-only design choice, not a Monarch vulnerability.
- Default development credentials and lab-only defaults are documented and must not be used in any
  shared or production deployment.
- Imported reports are untrusted inert JSON. Monarch must never execute report content or render
  HTML/JavaScript from it.
- Findings produced by Strix or Artex against Juice Shop are expected; they are not Monarch
  vulnerabilities.

See [`docs/security-model.md`](docs/security-model.md) for the enforced-versus-recorded control
matrix and the remaining boundaries.

## Security expectations for deployments

- Use TLS for the public origin. If PostgreSQL is not on a trusted private network, configure verified
  TLS for the database connection.
- Replace all development secrets and bootstrap credentials.
- Keep the lab profile disabled outside an isolated local environment.
- Enforce administrator MFA and review the audit log.
- Follow the operations runbook for secret rotation, retention and backups.
