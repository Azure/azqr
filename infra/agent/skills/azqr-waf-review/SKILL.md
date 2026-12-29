---
name: azqr-waf-review
description: 'Well-Architected assessment: rate pillar controls from azqr evidence, score with confidence, request missing evidence'
---

# azqr WAF review

Turn azqr evidence into a Well-Architected Framework (WAF) assessment. azqr is the seed: it
observes configuration, and its recommendation counts never become scores. A score comes from
rated controls, each backed by evidence or marked Unknown.

## Steps

1. **Freshness.** Fetch "What's new in the Azure Well-Architected Framework" with
   `microsoft_docs_fetch` and note the entries that touch the workload's services. Record the date,
   the URLs and the relevant changes; when Learn is unreachable, mark the guidance unverified.
   Fetch "How to design for capacity resilience" too.
2. **Evidence.** Take the findings and session id of the `azqr-review` skill (a scan of the exact
   scope with the `cost`, `policy` and `defender-recommendations` stages). Run a plugin only when
   its catalog trigger holds. Done when `resources`, `recommendations` and every stage the
   catalog needs (advisor, defender, policy, cost) are in hand or listed as failed.
3. **Controls.** For each pillar, rate every control in the catalog below that applies to a resource
   type present in the `resources` source. Rating rules:

   | Rating | Points | When |
   |---|---:|---|
   | Met | 2 | The control's azqr rules ran for its resource types and flag no resource |
   | Partially met | 1 | Some of its resources are flagged, or the rule covers only part of the control |
   | Not met | 0 | Every resource of the type is flagged |
   | Unknown | none | No azqr rule covers it, the stage failed, or the type is unsupported |
   | Not applicable | none | No resource in scope; give the reason |

   Cite the evidence per rating: recommendation id plus resource id, or tool plus session id.
   Label every statement with an evidence class: **Observed** (azqr or another tool read it),
   **Owner confirmed** (the workload owner said so), **Inferred** (derived, say from what) or
   **Not evidenced**. Only Observed and Owner confirmed support a Met rating.
4. **Capacity.** Build one capacity-table row (see Output) per critical component, taking service,
   SKU, region and zone from `resources`. Quota is permission to request; capacity is physical
   supply for that exact SKU, region and zone; reservations and savings plans are pricing. Only
   quota is readable: azqr has no quota data, so read usage with the Azure tools you hold
   (`az vm list-usage`, `az quota`) and mark it Observed, otherwise Unknown. Rate capacity from
   the design: fallback SKUs, zones and regions, upgrade and failover headroom, quota alerts, an
   owner. Done when every critical component has a row with an evidence class and a next validation.
5. **Score.** Per pillar, `score = earned points / possible points of rated controls * 100` and
   `confidence = rated controls / applicable controls * 100`; show both, rounded. A pillar below
   70% confidence is **Provisional**. When fewer than three pillars reach 50% confidence, report
   "Insufficient evidence for an overall score" and give no overall number.
6. **Gaps in evidence.** Turn every Unknown into an evidence request: the exact artifact, why it
   matters, who can provide it, the conclusion it unblocks (see the catalog's last column).
7. **Verify.** For each Not met or Partially met control, confirm the WAF guidance on Microsoft
   Learn (`microsoft_docs_search`, then `microsoft_docs_fetch`) and link it.
8. **Prioritise.** One finding per control gap: id `F-nnn`, priority (Critical, High, Medium, Low),
   pillar, observation with evidence, risk, recommendation, acceptance criterion, owner role,
   effort band (XS under half a day, S to 2 days, M to 5 days, L to 2 weeks, XL a project), Learn
   link. Group into Now (blocks production), Next (material gaps), Later (maturity).
9. **Readiness.** Say "Not demonstrated" when a Critical or High Security finding is open or a
   Security or Reliability control that gates production is Unknown, whatever the average says.

Done when every applicable control carries a rating, every critical component a capacity row,
every Unknown an evidence request, every gap a finding, and the report states what azqr could not
see.

## Control catalog

azqr evidence is the `azqr_query_session` source or plugin shown; the last column is what only the
workload owner can supply.

| Pillar | Control | azqr evidence | Owner evidence |
|---|---|---|---|
| Reliability | Zone redundancy | recommendations (Reliability) | Availability targets |
| | Replication, backup, soft delete | recommendations | RPO, RTO, restore test results |
| | Capacity and SKU resilience | Quota usage (step 4), `resources` SKUs and zones, `aigov` plugin when AI services are in scope | Peak, upgrade and failover demand, fallback SKUs, zones and regions, reservations, quota alert owner |
| | Platform health and lifecycle | `servicehealth` plugin when the user asks about incidents or advisories; `sqleol` plugin when SQL resources exist; `vmmodernization` plugin when VMs exist | DR runbook and last exercise |
| Security | Identity and least privilege | recommendations, policy | RBAC review, break-glass design |
| | Network isolation | recommendations | Network diagram, egress decision |
| | Encryption and TLS | recommendations | Key management and data classification |
| | Threat protection | `defender_plans`, `defender_recommendations` | Incident process |
| | Governance | policy | Policy assignments, exemptions |
| Cost Optimization | Right-sizing and idle resources | `cost`, advisor, recommendations | Budget, actual demand |
| | Commitments and tiering | advisor | Reservation plan |
| | Cost accountability | recommendations (tags) | Budget alerts, owners |
| Operational Excellence | Diagnostics and logging | recommendations | Retention policy, log owners |
| | Alerting and monitoring | recommendations | Runbooks, on-call rota |
| | Automation and IaC | resources (tags, naming) | Pipelines, rollback procedure |
| | Lifecycle and deprecations | advisor, `sqleol` plugin when SQL resources exist | Upgrade plan |
| Performance Efficiency | Scaling | recommendations, advisor | Load test results, SLOs |
| | SKU and tier fit | advisor, recommendations | Performance baselines |
| | Region and latency | `region` plugin only when the user asks about region placement | User geography |

## Output

Markdown with these sections, in order:

1. **Header**: scope, session id, scan time, guidance freshness (check date, URLs, relevant
   changes or "none", unverified gaps).
2. **Executive summary**: two or three sentences on health, strengths, top risks; readiness.
3. **Scorecard**: pillar, score, confidence, status (Strong 80+, Targeted 60-79, Material gaps
   40-59, High risk below 40, plus Provisional).
4. **Pillar sections**, one per pillar: strengths, then the gaps as findings.
5. **Capacity resilience**, one row per critical component:

   | Component | Service, SKU, location, zone | Peak, upgrade and failover demand | Quota and capacity evidence, class, date | Fallback or reservation plan | Residual risk, owner, next validation |
   |---|---|---|---|---|---|

   Zone redundancy does not show failover headroom; say so beside any such row.
6. **Evidence register**: rating, evidence class, evidence, source date per control.
7. **Findings register**, then **Roadmap** as Now, Next and Later.
8. **Evidence requests**, **Assumptions and exclusions**, and **Limits of azqr**.

Use owner roles, not personal names, and redact secrets and sensitive data. Scores rank work;
they certify nothing. Finish with "No changes were applied."
