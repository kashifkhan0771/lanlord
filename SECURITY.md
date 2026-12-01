# Security policy

Lanlord holds your router's admin password and can change router settings,
so we take security problems in it seriously.

## Reporting a problem

**Please do not open a public issue for a security problem.**

Report it privately through GitHub instead: open the repository's
**Security** tab and click **Report a vulnerability**. Only the maintainers
can see the report.

Please include:

- what an attacker could do, and what they need first (for example "a web
  page the user visits" or "a device on the same Wi-Fi");
- steps to reproduce it, or a short proof of concept;
- the Lanlord version (`lanlord version`) and your operating system.

You will get a reply within a week. Once a fix is released, we will credit
you in the release notes unless you would rather stay anonymous.

## Supported versions

Only the latest release gets security fixes. Please update before
reporting.

## What counts

In scope, for example:

- another website or program reaching Lanlord's API, the dashboard or the
  recorder proxy without the user's consent (for example through DNS
  rebinding or a missing CSRF check);
- the router password, Wi-Fi passwords, session cookies or other secrets
  ending up in the database, logs, captures or reports;
- the redaction in `lanlord report`, the recorder or the router report
  missing a secret;
- Lanlord's router client or recorder proxy connecting to anything other
  than the router;
- a driver that can lock a user out of their router or change a setting
  they did not ask for;
- a driver script getting out of its sandbox: reading files, running
  programs, or reaching anything other than the router.

Out of scope:

- security problems in a router itself. Please report those to the router's
  maker or your ISP;
- someone who already controls the user's computer or account.

## How Lanlord protects you

- It listens only on 127.0.0.1. Other devices cannot reach it.
- It checks the Host header on every request (against DNS rebinding) and
  requires a CSRF token on every change.
- The router password is kept in the operating system's keychain, never in
  Lanlord's database or logs.
- Its connection to the router can reach only the router, and accepts the
  router's own certificate for the router only.
- Logs, captures and reports go through a redaction step that masks
  passwords, tokens, cookies, public IP addresses and device MAC addresses.
  Logs hold only short error messages, never request bodies.
- It saves a snapshot before every change it makes, so changes can be
  rolled back, and it tries the router password once and never again.
