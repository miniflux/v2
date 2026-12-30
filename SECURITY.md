# Security Policy

## Supported Versions

Only the **latest stable release** receives security fixes.

## Before Reporting

- Check that the issue still happens on the latest release and on the `main` branch. Many reports are about issues that are already fixed.
- Search the [published advisories](https://github.com/miniflux/v2/security/advisories) and the [commit history](https://github.com/miniflux/v2/commits/main).
- Reproduce the issue on a running Miniflux instance. Reading the code is not enough.

Duplicates and issues already fixed on `main` will be closed without reply.

## Out of Scope

The behaviors below are intentional.

### Rate Limiting

Miniflux intentionally delegates rate limiting for incoming HTTP requests to the reverse proxy.

- Missing rate limiting, brute-force protection, or account lockout is out of scope for all endpoints, including the login page and the APIs.
- Resource exhaustion is out of scope when it results solely from a high volume of requests, including the expected CPU cost of password verification.

### Credentials Separate from the Password

API keys, passkeys, and Fever and Google Reader credentials are managed separately from the account password.

- Creating or changing them from a signed-in session does not require the current password.
- Changing the password signs out other web sessions, but does not revoke these credentials. If you suspect a compromise, review and revoke them too.
- An API key grants full access to its account, including changing the password. API keys with limited permissions are not supported.

### Proxies Configured by the Administrator

Proxies set with `HTTP_CLIENT_PROXY`, `HTTP_CLIENT_PROXIES`, `HTTP_PROXY`, or `HTTPS_PROXY` are trusted. The proxy decides which destinations are allowed, so reaching a private network through it is out of scope.

This does not apply to the proxy URLs that users set on their feeds.

### NAT64 with a Network-Specific Prefix

A NAT64 prefix chosen by the network operator looks like any other public IPv6 address, so Miniflux cannot check the IPv4 address embedded in it. The gateway decides which destinations are allowed, so reaching a private network through it is out of scope. Block private IPv4 addresses on the gateway.

This does not apply to the reserved prefixes `64:ff9b::/96` and `64:ff9b:1::/48`, which Miniflux checks.

## Reporting a Vulnerability

Use **[GitHub Security Advisories](https://github.com/miniflux/v2/security/advisories/new)** to report vulnerabilities privately.

If you are not familiar with this feature, read the [GitHub documentation](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing/privately-reporting-a-security-vulnerability).

> [!IMPORTANT]
> GitHub Security Advisories is the only accepted channel.
> Reports sent by email, or posted in public issues, pull requests, or discussions, will not be considered.

## What to Include

- Affected version and configuration
- Who can exploit it (anyone, a logged-in user, a feed author) and what they get
- Steps to reproduce on a running instance, or a proof of concept

One issue per report. Keep it short.

## AI Tools

You can use AI tools, but you are responsible for the report.

- Verify the issue yourself before submitting it. You must be able to explain it.
- Write the report yourself. Don't paste AI output.

Reports that are vague, speculative, or that cannot be reproduced will be closed without further discussion.
