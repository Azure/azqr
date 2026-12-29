---
name: azqr-remediation-planning
description: 'Plan azqr remediations: Learn-verified steps, IaC, phases, rollback, validation, approval list'
---

# azqr remediation planning

Plan and suggest; a human applies. The plan is the deliverable.

## Steps

1. **Input.** Take findings from the reviewer or the report. Without them, read
   `azqr_query_session` (High first; filter by `recommendationId`, `resourceType`,
   `resourceGroup`). Keep the session id.
2. **Verify** each distinct recommendation (not each resource): `microsoft_docs_search`, then
   `microsoft_docs_fetch` on the best page, starting from the finding's `learn` link;
   `microsoft_code_sample_search` for Bicep, Terraform or CLI samples. Done when every
   recommendation has a page or is flagged "undocumented" with a hypothesis.
3. **Entry** per recommendation:
   * Goal and affected resources (IDs, or a count with its query).
   * Ordered steps with the Learn link.
   * IaC or CLI snippet from verified docs, with placeholders like `<resource-group>`, marked as a
     suggestion to review.
   * Effort: S (under 1 hour), M (under 1 day), L (longer).
   * Risk: Low, Medium, High, with the reason (downtime, data movement, cost, breaking change).
   * Dependencies on other entries (private endpoints before disabling public access).
   * Rollback.
   * Validation: the `azqr_query_session` call (`recommendationId` plus `resourceId`) that returns
     no rows after a re-scan, plus any service-side check.
   * Cost impact for SKU, replication or monitoring changes.
4. **Phases**:
   * 1, quick wins: Low risk, S effort, toggles and tags, no downtime. High-impact security
     findings land here unless the fix risks downtime.
   * 2, planned changes: networking, identity, diagnostics, backup, SKU; needs a change window.
   * 3, structural: redesigns, zone redundancy, region moves, migrations.
   Order within a phase by dependency, then impact, then effort.
5. **Verify the fix.** After a human applies a phase: new scan of the same scope,
   `azqr_compare_sessions` (old as source), report which recommendations dropped and which stayed.
6. **Approval list**: action, resource id, scope, phase, one line per item, for explicit approval.

Done when every finding is in exactly one phase entry and carries rollback and validation.

## Output

Markdown: summary (entries and effort per phase), a table per phase, the entries, the verification
loop, the approval list, and "No changes were applied."

Escalate to a human when a fix may lose data, needs access the agent lacks, or the impact is
unclear.
