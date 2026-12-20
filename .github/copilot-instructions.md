# Copilot instructions for azqr

Azure Quick Review (azqr) is a Go CLI (cobra) that scans Azure resources and reports compliance/best-practice findings (Excel/CSV/JSON/Markdown reports, plus an HTTP API + embedded web UI and an MCP server).

## Build, lint, test

```bash
make build            # binary in bin/<os>_<arch>/azqr (web UI placeholder unless `make release`)
make lint             # golangci-lint v2 (auto-installed to ./bin); `make lint-all` is stricter
make test             # lint + vet + tidy + validate-yaml + validate-scanners + json + `go test -race ./...`
go test ./internal/pipeline/...                    # one package
go test ./internal/models -run TestName -v         # single test
make test-integration # needs Azure creds + Terraform fixtures (test/integration, build tag `integration`)
make web-lint / web-test / web   # React/Vite UI in web/ (Node 20.19+); output embedded from internal/webui/dist
make api-types        # regenerate web/src/api/schema.d.ts after editing internal/httpapi/openapi.yaml
```

`make test` must pass before a PR. `make json` regenerates `data/recommendations.json` (via `azqr rules --json`) and CI checks for a diff, so re-run and commit it when recommendations change. `make tidy` fails on any go.mod/go.sum diff.

## Architecture

- **Pipeline** (`internal/pipeline`): a scan is a sequence of `Stage`s (`Name/Execute/Skip`) sharing a `ScanContext`, assembled in `builder.go`: profiling → init → subscription discovery → resource discovery → graph scan → diagnostics → advisor → defender → policy → Arc SQL → cost → plugins → findings summary → report rendering. There is a reduced pipeline for plugin-only runs. Add behaviour as a new stage rather than growing an existing one.
- **Two recommendation sources**:
  - **Resource Graph (ARG) recommendations** — declarative, under `internal/graph/{azqr,aprl,azure-orphan-resources}/azure-resources/<Provider>/<resourceType>/`: a `recommendations.yaml` plus `kql/<id>.kql` per recommendation (`aprlGuid` links them). `aprl` is the vendored Azure Proactive Resiliency Library (no longer a submodule); `azqr` holds azqr-authored ones. Executed by `internal/graph/graph_scanner.go`.
  - **Go scanners** (`internal/scanners/...`, ARM SDK based) for things not expressible in KQL (diagnostic settings, advisor, defender, cost, policy, etc.). Scanners implement `models.IAzureScanner` and are registered by service abbreviation in `internal/scanners/registry/scanners.go` (an `init()` registers the map into `internal/models`).
- **Plugins** (`internal/plugins`, `internal/scanners/plugins/*`): extra analyses (aigov, carbon, region, servicehealth, sqleol, vmmodernization, zone). Either internal Go plugins (embed `.kql`/`.yaml` via `go:embed`) or YAML plugins with graph queries. Each plugin's columns are declared via `ColumnMetadata`; `header_consistency_test.go` enforces consistency between headers and rows.
- **Surfaces**: `cmd/azqr/commands` (CLI, one file per command), `internal/httpapi` (REST API; contract in `openapi.yaml`), `internal/webui` (embeds `dist`), `internal/mcpserver` (MCP tools/prompts), `internal/renderers` (report output), `internal/models` (shared types, filters, `ScanParams`).
- `hack/code/*` holds generators/validators run via `go run` (SKU list, latency matrix, recommendation validation, NOTICE). Generated files are named `zz_generated.*`; don't hand-edit them.

## Conventions

- Every `.go` file starts with `// Copyright (c) Microsoft Corporation.` / `// Licensed under the MIT License.`
- Adding/changing an ARG recommendation: edit `recommendations.yaml` and its `kql/*.kql`, then run `make validate-yaml validate-scanners json`. Use the `kql-validator` skill to check KQL against the recommendation definitions.
- Errors: wrap with `fmt.Errorf("...: %w", err)`, lowercase messages, no trailing punctuation. Logging uses `zerolog` (`github.com/rs/zerolog/log`).
- Godoc-style comments on exported identifiers, starting with the identifier name. Further Go style rules are in `.agents/instructions/go.instructions.md`.
- Auth must keep working for service principal env vars, managed identity and Azure CLI (see `internal/az/cred.go`); Azure SDK clients should be built with the shared client options in `internal/az`.
- Tests are table-driven and run with `-race`; unit tests must not require Azure access (those live in `test/integration` behind the `integration` tag, with Terraform fixtures in `test/fixtures`).
- Docs site (Hugo) lives in `docs/`; update `README.md`/docs when adding services or commands. PRs follow `.github/pull_request_template.md` and should reference an issue.
