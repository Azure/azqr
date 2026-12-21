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

# Remote access: explicit opt-in, allowed host names, TLS
azqr mcp --mode http --addr 0.0.0.0:8443 --allow-remote \
  --allowed-host mcp.example.com:8443 --tls-cert cert.pem --tls-key key.pem
```

| Flag | Purpose |
|------|---------|
| `--mode` | `stdio` (default) or `http`. stdio never writes to stdout except protocol messages. |
| `--addr` | HTTP listen address. Default `127.0.0.1:8080`; the endpoint is `/mcp`. |
| `--token` | Bearer token for HTTP. Falls back to `AZQR_MCP_TOKEN`, otherwise a random token is generated. Must be at least 16 characters. |
| `--allow-remote` | Required to listen on a non-loopback address. |
| `--allowed-host` | Extra accepted `Host` values (`host:port`). Other hosts and foreign `Origin` headers are rejected. |
| `--tls-cert`, `--tls-key` | Serve HTTPS. |
| `--rate-limit` | Requests per minute per client and token (default 600, `0` disables). |
| `--unmask` | Show subscription IDs unmasked. IDs are masked by default. |
| `--allow-destructive` | Register `azqr_delete_session`, which also asks for confirmation. |
| `--allow-export` | Register `azqr_export_session` in HTTP mode. It is always available in stdio mode. |
| `--store-path` | Session store location (default `~/.azqr/azqr.db`). |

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
| `azqr_find_findings` | Query findings by `source` (recommendations, resources, advisor, defender, policy, cost and more) with filters, paging and `listFilters` (which also returns per-value `facets` counts for recommendations and resources). |
| `azqr_compare_sessions` | Compare two sessions. |
| `azqr_list_services`, `azqr_get_recommendations` | Reference data: supported services and the recommendation catalog. |
| `azqr_export_session` | Write xlsx, json or csv files for a session to an absolute `outputDir`. |
| `azqr_delete_session` | Delete a session (only with `--allow-destructive`). |

Resources: `azqr://services`, `azqr://recommendations` and `azqr://sessions/{id}/summary`. Prompts guide common workflows such as a full scan or region selection.

Typical flow: `azqr_list_scopes` → `azqr_start_scan` → `azqr_get_scan` with `waitSeconds` → `azqr_get_session` → `azqr_find_findings`.

Results are structured JSON with an output schema. Failures are returned as tool errors that say how to fix the call.

## Migrating from the previous tools

This release is a breaking change to the MCP interface.

| Removed | Replacement |
|---------|-------------|
| `scan` | `azqr_start_scan` + `azqr_get_scan` |
| `scan-<plugin>` (six tools) | `azqr_run_plugin` |
| `query-results` | `azqr_find_findings` |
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
docker run --rm -p 8765:8765 -v azqr-data:/data ghcr.io/azure/azqr ui --addr 0.0.0.0:8765 --allow-remote
```
