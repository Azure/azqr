---
name: azqr-reporting
description: 'Write the azqr report: summary, scorecard, findings by pillar, drift, missing evidence'
---

# azqr reporting

Build the report from azqr tool results or caller-supplied findings. Fetch missing numbers with
`azqr_get_session` or `azqr_query_session`.

## Report

1. **Executive summary**: scope, session id, scan time, counts per impact and pillar, the three
   top risks in one sentence each, verdict (healthy, needs attention, at risk).
2. **Scorecard**: pillar by High, Medium, Low counts, with impacted resources.
3. **Findings** by pillar, then High, Medium, Low. One row per recommendation, with its resource
   count. Row: recommendation id, resource type, observation, why it matters
   (`potentialBenefits`), first 10 resource IDs plus a count, Learn link, automation available.
4. **Other sources**: Advisor, Defender, policy, Arc SQL, cost; a short table each, with counts.
5. **Plugin analyses** that ran: a paragraph and table each.
6. **Drift** since the previous session: resources added or removed, recommendations whose
   impacted-resource count changed; "no earlier session" when none.
7. **Missing evidence**: services azqr does not cover, partial or failed stages, excluded scopes,
   unverified claims.
8. **Next step**: hand over to the remediation planner; end with "No changes were applied."

Done when every finding of the session sits in a row of section 3 or 4 and every count traces to a
tool result.

## Style

Cite each claim with recommendation id plus resource id, or tool plus session id. Label
hypotheses. Deliver Markdown in the chat; remediation steps belong to the remediation planner.
