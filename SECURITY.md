# Security Policy

`codex_oracle` is currently a developer preview.

## Supported Versions

| Version | Supported |
| --- | --- |
| 0.1.x preview | Security fixes best effort |

## Reporting A Vulnerability

Do not include secrets, cookies, tokens, private prompts, or private repository contents in public
reports.

For non-sensitive issues, open a GitHub issue in the project repository. For sensitive issues, use
GitHub private vulnerability reporting if it is enabled for the repository, or contact the maintainer
through a private channel before sharing exploit details.

## Security Boundaries

- The plugin does not require `OPENAI_API_KEY`.
- The live workflow depends on the external `chrome@openai-bundled` companion plugin and the user's
  already signed-in Chrome session.
- The plugin must not read, copy, persist, or log browser cookies or credentials.
- CAPTCHA, Cloudflare, and human-verification checks must not be bypassed.
- Treat all files and web content passed into a consult as untrusted reference material.
- Set `ORACLE_WORKSPACE_ROOT` to an absolute directory in the MCP host environment to pin file
  selection for a server shared with agents at different trust levels.
- Legacy CDP stages upload bundles in a temporary directory restricted to the server user and
  removes that directory when the call returns. Legacy request prompts, follow-ups, and rendered
  bundles are kept out of the session store. Terminating the process abruptly can leave a private
  temporary directory behind.

## Preview Caveats

- Windows binaries are currently unsigned.
- macOS binaries are currently not signed or notarized.
- macOS support has been cross-compiled and dry-run verified, but not executed on physical macOS
  hardware in this development environment.
