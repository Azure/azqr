---
title: Web UI
description: Browse scan sessions, drill into recommendations and resources, compare sessions, and start scans from a local web dashboard.
weight: 3
---

`azqr ui` starts a local web dashboard served by the azqr binary itself. It reads the session store that `azqr scan` writes and can also start new scans, so no extra service or database is needed.

## Start the UI

```bash
azqr ui
```

The command prints a URL such as `http://127.0.0.1:8765/?token=...` and opens it in your default browser. Pass `--open=false` to only print it, for example on a headless machine. The token is generated on every start and is exchanged once for an HttpOnly, `SameSite=Strict` cookie; the page then redirects to the same address without the token.

| Flag | Description |
| --- | --- |
| `--addr` | Address to listen on. Default `127.0.0.1:8765`. |
| `--open` | Open the launch URL in the default browser. Default `true`; use `--open=false` to disable. |
| `--unmask` | Show subscription IDs in full. By default they are masked in the UI and in exports. |
| `--allow-remote` | Allow a non-loopback address. The UI is then served over plain HTTP and the token is the only protection. |
| `--allowed-host` | Extra `Host` header value (`host:port`) to accept; use together with `--allow-remote`. |
| `--auth` | `token` (default) or `oidc`; see [Authentication behind a proxy](#authentication-behind-a-proxy). |
| `--oidc-issuer`, `--oidc-audience`, `--oidc-required-claim`, `--oidc-token-header` | OIDC validation settings, as for `azqr mcp` (see the MCP server page). |
| `--store-path` | Path to the SQLite session store. Default `~/.azqr/azqr.db`. |

## Authentication behind a proxy

With `--auth oidc` the launch token and cookie are not used. Every `/api/` request must carry a valid JWT, either as `Authorization: Bearer` or in the header named by `--oidc-token-header`. Browsers cannot attach a bearer token on their own, so run the UI behind an authenticating proxy such as Azure Container Apps authentication (Easy Auth), which signs users in and forwards their token in a header. azqr still validates that token, so a spoofed header is rejected. With OIDC enabled, `https` origins on an allowed host are accepted, and `--allowed-host` also accepts a bare host name for a proxy on the default port.

## What you can do

* **Sessions**: history of recorded scans with status, headline counts, and a trend of impacted resources per scope. Sort by start time, status, kind, resource or impacted counts, or duration, and narrow the list with a **From**/**To** date range (both are kept in the URL). Select two sessions to compare them. Each point of the trend chart can be reached with the keyboard and reads out the session date and its values; **Show as table** lists the same data as a table with a link to each session.
* **Session overview**: headline counts with their change since the previous scan of the same scope, a posture score, impacted resources by impact, category, and resource type; top recommendations; and the stages that ran.
* **Posture score**: the percentage of discovered resources with no finding, overall and per category, rounded to one decimal place. Findings in the SLA category are not counted, and findings on resources that were not discovered (for example subscription-level findings) do not lower the score. A category score is the percentage of resources with no finding in that category. The score is shown only when the scan discovered resources.
* **Recommendations and Resources**: searchable, sortable, paged tables with server-side filters. Each filter accepts several values (values of one filter are combined with OR, different filters with AND) and shows how many rows of the session match each value. Active filters appear as removable chips, with **Clear all** to reset them. Open a row for the full recommendation, or open a resource to see all of its recommendations and its Advisor, Defender, and Policy results. On **Recommendations**, switch from **By finding** to **By recommendation** to see one row per recommendation with its impacted resource count; open a row to list the findings of that recommendation.
* **Advisor, Defender, Policy, Arc SQL, and Costs**: one tab per additional result source, shown when the scan included the matching stage (the tab label shows the row count, and the overview links to each tab). Each tab has searchable, sortable, paged tables with server-side filters such as impact, category, tier, severity, compliance state, policy, status, edition, service, and subscription. Subscriptions are shown by name, with the ID as a tooltip, in the tables and the subscription filter. Defender shows plans and recommendations; Costs also shows totals per currency, by service and by subscription.
* **Compare**: added, removed, and changed resources and recommendations between two sessions. The **Findings** tab lists each recommendation and resource pair as **New** (only in the newer session), **Resolved** (only in the older session), or **Unchanged**, with counts for each and filters for change, impact, and search. New and unchanged findings link to the resource in the newer session; resolved findings link to the older one.
* **Export**: download a session as Excel, CSV (a zip of CSV files), JSON, or SARIF.
* **Delete**: remove a session and its data after confirming. A running session cannot be deleted.
* **Scan**: choose subscriptions or management groups (listed from your Azure credentials; IDs can also be typed), resource groups, services, stages, and stage options, then follow the stage progress live. A running scan can be cancelled. After a page reload the page reconnects to the running scan.

The UI follows your system light or dark preference; use the button in the header to switch.

## Credentials

Scans started from the UI use the same Azure credentials as `azqr scan` (for example Azure CLI login or environment variables) and need the same permissions. If the credentials are missing or expired, the scan page shows the error returned by Azure.

## Security

* The server listens on loopback only. Non-loopback addresses are refused unless `--allow-remote` is set.
* Requests need the launch token, sent as the cookie described above. Requests without it get `401`; requests with a foreign `Host` or `Origin` header get `403`.
* Subscription IDs are masked unless you pass `--unmask`. A banner in the header shows the current masking mode. Masking also covers subscription IDs inside resource IDs, policy IDs, and portal links.
* Anyone who has the URL with the token can start scans with your Azure credentials. Do not share it.

## Limits

* One scan runs at a time. Starting another returns a conflict error.
* Progress is reported per stage; a long stage such as the Resource Graph query has no finer progress.
* The scan history shown on the Scan page covers the scans of the current server run only. Sessions persist in the store.

## Shared stores

When `AZQR_POSTGRESQL` is set, azqr uses that PostgreSQL database instead of the local SQLite file. All sessions in it are visible to anyone who runs `azqr ui` against it; there is no per-user access control.

To connect with Microsoft Entra instead of a password, also set `AZQR_POSTGRESQL_AUTH=entra` and leave the password out of the connection string, for example `postgres://<principal-name>@<server>.postgres.database.azure.com:5432/azqr?sslmode=require`. azqr then requests an access token with the `DefaultAzureCredential` chain every time it opens a connection, so it works with a managed identity (set `AZURE_CLIENT_ID` for a user-assigned one), the Azure CLI or a service principal. The principal needs to be a PostgreSQL Entra administrator or have equivalent rights on the database. In sovereign clouds, set `AZQR_POSTGRESQL_TOKEN_SCOPE` to the cloud's `ossrdbms-aad` scope.

## API

The UI is a client of a local JSON API under `/api/v1`. The contract is available at `/api/v1/openapi.yaml` while the server runs.

## Develop the UI

The frontend lives in `web/` (React, TypeScript, Vite, MUI). It needs Node.js 20.19 or later.

```bash
make web                  # build into internal/webui/dist
make release              # build the UI, then the azqr binary with the UI embedded
make api-types            # regenerate web/src/api/schema.d.ts after changing the API contract
make web-e2e              # build the UI, then run the Playwright journeys with axe WCAG 2.2 AA scans
```

`make web-e2e` starts `hack/code/e2e_server`, which serves the built UI and the real API over a temporary store seeded with two sessions (no Azure access), and runs the journeys in `web/e2e/` in Chromium. Every visited page must have no axe violations. The first run downloads Chromium; on a fresh Linux machine run `cd web && npx playwright install --with-deps chromium` once to add the system libraries it needs.

A plain `go build` works without Node and serves a placeholder page instead of the UI. For hot reload, run `azqr ui`, then in `web/` run `AZQR_UI_TOKEN=<token> npm run dev`; the dev server proxies `/api` to `http://127.0.0.1:8765` (override with `AZQR_UI_URL`).
