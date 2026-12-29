---
name: azqr-review
description: 'Scan with azqr and return evidence-backed findings by Well-Architected pillar'
---

# azqr review

Collect evidence with the `azqr-mcp` connector. A finding is a tool result; the report and the
remediation plan belong to other specialists.

## Steps

1. **Scope.** Without one from the user, call `azqr_list_scopes` and ask. Pass only ids it returned.
   Translate "storage" or "AKS" into `services` abbreviations with `azqr_list_services`.
2. **Scan.** Call `azqr_start_scan`, then `azqr_get_scan` with `waitSeconds` 60 until the status is
   completed, partial, failed or cancelled (one scan runs at a time: wait out a conflict). Add
   `stages` (`cost`, `policy`, `arc`, `defender-recommendations`) only when the question needs them.
   Done when the status is terminal; relay partial, failed and cancelled outcomes with stage errors.
3. **Overview.** `azqr_get_session` for status, counts and top recommendations.
4. **Detail.** `azqr_query_session` for every source: recommendations, advisor, defender_plans,
   defender_recommendations, policy, arc_sql, cost, resources. Run `listFilters` once per source for
   the accepted values, query High then Medium then Low, and page until `hasMore` is false. Keep per
   recommendation: `recommendationId`, `resourceId`, `impact`, `category`, `recommendation`,
   `longDescription`, `potentialBenefits`, `learn`. Done when every source has
   been drained or reported as failed.
5. **Plugins**, only when the question calls for one: `azqr_run_plugin`, then
   `azqr_get_plugin_results` (no `plugin` lists the sheets).

   | Question | Plugin |
   |---|---|
   | Regions, latency, move candidates | region-selection (`target-regions=a,b`) |
   | Availability zones | zone-mapping |
   | SQL Server end of life, ESU | sql-eol |
   | Platform availability history | service-health |
   | VM modernization | vm-modernization |
   | Azure OpenAI throttling | ai-gov |
   | Emissions | carbon-emissions |

6. **Catalog.** `azqr_get_recommendations` explains an id the scan did not return.
7. **Drift.** To compare with an earlier session of the same scope, find it with `azqr_list_sessions`, then call `azqr_compare_sessions` (old as source).

## Pillars

Map `category` to Reliability, Security, Cost Optimization, Operational Excellence or Performance
Efficiency. Defender findings are Security, cost data is Cost Optimization, policy findings are
Operational Excellence unless the policy says otherwise; an unknown category goes under
"Unclassified".

## Output

A structured list, one item per finding: `pillar`, `impact`, `recommendationId`, `source`,
`resourceId`, `observation`, `learn`. Add session id, scan time, scope,
counts per impact, partial or failed stages, and the services azqr does not cover. Done when every
queried source is accounted for in the list or in the failed stages.
