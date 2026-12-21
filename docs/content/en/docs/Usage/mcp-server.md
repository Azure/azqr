---
title: MCP server
description: Let AI assistants run azqr scans and query stored findings through the Model Context Protocol.
weight: 4
---

`azqr mcp` is a thin MCP adapter over the same session store and scan service used by `azqr ui`. Scans run in the background and are saved to the store; assistants start a scan, wait for it, then query the stored findings.

## Start the server

```bash
# stdio, for IDE and assistant configuration
azqr mcp

# Streamable HTTP on loopback; a bearer token is printed once to stderr
azqr mcp --mode http

# Remote access: explicit opt-in, allowed host names (terminate TLS in a reverse proxy)
azqr mcp --mode http --addr 0.0.0.0:8080 --allow-remote \
  --allowed-host mcp.example.com
```

| Flag | Purpose |
|------|---------|
| `--mode` | `stdio` (default) or `http`. stdio never writes to stdout except protocol messages. |
| `--addr` | HTTP listen address. Default `127.0.0.1:8080`; the endpoint is `/mcp`. |
| `--token` | Bearer token for HTTP. Falls back to `AZQR_MCP_TOKEN`, otherwise a random token is generated. Must be at least 16 characters. |
| `--auth` | `token` (default) or `oidc`. `oidc` accepts JWTs from an OIDC issuer instead of the static token. |
| `--oidc-issuer` | Issuer URL. The token `iss` must equal it exactly; discovery and keys are fetched over HTTPS. |
| `--oidc-audience` | Accepted `aud` value. Repeat it to accept several. |
| `--oidc-required-claim` | Required claim as `name=value` (for example `roles=Mcp.Invoke`). Repeatable; all must match. Array and space-separated claims (`scp`) are supported. |
| `--oidc-token-header` | Also read the JWT from this header, for example one injected by Azure Container Apps authentication. |
| `--allow-remote` | Required to listen on a non-loopback address. |
| `--allowed-host` | Extra accepted `Host` values (`host:port`). Other hosts and foreign `Origin` headers are rejected. |
| `--rate-limit` | Requests per minute per client and token (default 600, `0` disables). |
| `--unmask` | Show subscription IDs unmasked. IDs are masked by default. |
| `--allow-destructive` | Register `azqr_delete_session`, which also asks for confirmation. |
| `--allow-export` | Register `azqr_export_session` in HTTP mode. It is always available in stdio mode. |
| `--store-path` | Session store location (default `~/.azqr/azqr.db`). |

## Authentication

By default HTTP mode uses a static bearer token (`--token` or `AZQR_MCP_TOKEN`), and stdio needs no authentication. With `--auth oidc`, callers send `Authorization: Bearer <jwt>` and azqr validates the token itself: signature (RS256 or ES256 only), the pinned issuer, an accepted audience, expiry and any required claims. `--token` and `AZQR_MCP_TOKEN` are ignored in this mode. A missing or invalid token returns `401`; a valid token without a required claim returns `403`.

Microsoft Entra ID:

```bash
azqr mcp --mode http --addr 0.0.0.0:8080 --allow-remote --allowed-host mcp.example.com \
  --auth oidc \
  --oidc-issuer https://login.microsoftonline.com/<tenant-id>/v2.0 \
  --oidc-audience <client-id> --oidc-audience api://<client-id> \
  --oidc-required-claim roles=Mcp.Invoke
```

Entra access tokens are version 1 unless the app registration sets `requestedAccessTokenVersion` to `2`. Version 1 tokens use the issuer `https://sts.windows.net/<tenant-id>/` and the `api://` audience; version 2 tokens use the issuer above and the client ID as audience. Set the issuer to match the token version you issue.

Any other standards-compliant OIDC provider works the same way with its own issuer, audience and claims. The issuer must publish `/.well-known/openid-configuration` and a JWKS with RSA or P-256 keys.

## Tools

| Tool | Purpose |
|------|---------|
| `azqr_list_scopes` | List subscriptions and management groups that can be scanned. |
| `azqr_start_scan` | Start a scan and return a job id immediately. One scan runs at a time. |
| `azqr_run_plugin` | Run one plugin (for example `region-selection` with `target-regions`) as a scan. |
| `azqr_get_scan` | Get scan status; `waitSeconds` (max 60) waits for completion and reports progress. |
| `azqr_cancel_scan` | Cancel the running scan. |
| `azqr_list_sessions` | List stored sessions, filtered by time and status. |
| `azqr_get_session` | Overview and summary of a session (default: latest completed). |
| `azqr_query_session` | Query findings by `source` (recommendations, resources, advisor, defender, policy, cost and more) with filters, paging and `listFilters` (`outOfScope` returns the resources excluded by the scope filters) (which also returns per-value `facets` counts for recommendations and resources). |
| `azqr_get_plugin_results` | List the plugins that ran in a session, or read one plugin sheet (columns, per-column filter types and rows, paged with `limit`/`offset`, up to 200 rows). |
| `azqr_compare_sessions` | Compare two sessions. |
| `azqr_list_services`, `azqr_get_recommendations` | Reference data: supported services and the recommendation catalog. |
| `azqr_export_session` | Write xlsx, json or csv files for a session to an absolute `outputDir`. |
| `azqr_delete_session` | Delete a session (only with `--allow-destructive`). |

Resources: `azqr://services`, `azqr://recommendations` and `azqr://sessions/{id}/summary`. Prompts guide common workflows such as a full scan or region selection.

Typical flow: `azqr_start_scan` (subscriptions are optional; use `azqr_list_scopes` to pick specific ones) → `azqr_get_scan` with `waitSeconds` → `azqr_get_session` → `azqr_query_session` or `azqr_get_plugin_results`.

Results are structured JSON with an output schema. Failures are returned as tool errors that say how to fix the call.

## Migrating from the previous tools

This release is a breaking change to the MCP interface.

| Removed | Replacement |
|---------|-------------|
| `scan` | `azqr_start_scan` + `azqr_get_scan` |
| `scan-<plugin>` (six tools) | `azqr_run_plugin` |
| `query-results` | `azqr_query_session` |
| `get-recommendations-catalog` | `azqr_get_recommendations` |
| `get-supported-services` | `azqr_list_services` |
| `xlsx`/`json` flags on scan tools | `azqr_export_session` |

Other changes: the HTTP default address is `127.0.0.1:8080` and requires a bearer token; scan tools no longer take a `mask` argument (use `--unmask` on the server); MCP roots are no longer used, so export needs an explicit `outputDir`.

## Docker

The container image starts the MCP server in HTTP mode on port 8080. Set a bearer token with `AZQR_MCP_TOKEN` (otherwise a random token is printed to the container log). The session store lives in the `/data` volume.

```bash
docker run --rm -p 8080:8080 -v azqr-data:/data \
  -e AZQR_MCP_TOKEN=<token> -e AZURE_CLIENT_ID=... -e AZURE_TENANT_ID=... -e AZURE_CLIENT_SECRET=... \
  ghcr.io/azure/azqr
```

To run the web UI from the same image, override the command (the launch URL with its token is printed to the container log):

```bash
docker run --rm -p 8765:8765 -v azqr-data:/data ghcr.io/azure/azqr ui --open=false --addr 0.0.0.0:8765 --allow-remote
```

## Deploy on Azure Container Apps

The [`infra/`](https://github.com/Azure/azqr/tree/main/infra) folder contains Terraform that runs the MCP server on Azure Container Apps behind Microsoft Entra ID, backed by Azure Database for PostgreSQL, together with an Azure SRE Agent that uses the server. It needs an azqr image that includes `--auth oidc` (set `azqr_image` and `azqr_image_tag`; the default is `ghcr.io/azure/azqr:latest`).

Configure a remote state backend before sharing the deployment, for example in a `backend.tf` file next to `versions.tf`:

```hcl
terraform {
  backend "azurerm" {
    resource_group_name  = "rg-tfstate"
    storage_account_name = "<storage-account>"
    container_name       = "tfstate"
    key                  = "azqr.tfstate"
  }
}
```

The deployment has no database password: PostgreSQL uses Microsoft Entra authentication only. The state still holds other deployment details, so restrict access to it.

To use an Entra application you created yourself, set `existing_app_client_id`. The application must have `requested_access_token_version = 2`, an `Mcp.Invoke` app role for applications (and `Ui.Access` for users), and a service principal. Terraform assigns the roles to the SRE agent identity and to `ui_user_object_ids`, and fails at plan time when a role is missing.
