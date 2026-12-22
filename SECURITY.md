# Security Policy

## Reporting a Vulnerability

Because this software controls physical CNC machinery and exposes an HTTP/WebSocket API for shop-floor and remote control, we take security issues seriously.

If you discover a security vulnerability, **please do not open a public GitHub issue**. Instead, report it privately using **GitHub Security Advisories** ("Report a vulnerability" under the **Security** tab of this repository).

Please include:
- A description of the vulnerability and potential impact (e.g., unauthorized machine control, path traversal, RCE, or OTA tampering).
- Steps to reproduce or a proof of concept.
- Affected version(s) and platform(s).

We will acknowledge receipt and work with you on a fix before public disclosure.

## Shop-Floor Network Guidance

- Do not expose the controller's HTTP/WebSocket server directly to the public internet.
- Run the controller only on trusted local/shop networks or behind an authenticated tunnel/VPN.
