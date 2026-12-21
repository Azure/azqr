import { useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import type { ColumnDef } from '@tanstack/react-table'
import { Box, Link, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'
import {
  api,
  type AdvisorRecommendation,
  type ArcSQLInstance,
  type CostItem,
  type CostSummary,
  type DefenderPlan,
  type DefenderRecommendation,
  type PolicyResult,
  type SourceFilterOptions,
  type SourceFilters,
} from '../api/client'
import { SourceList, useSourceFilters } from '../components/SourceList'
import { ErrorState, ImpactChip } from '../components/common'
import { ResourceCell } from '../components/ResourceCell'
import { SubscriptionCell } from '../components/SubscriptionCell'
import { subscriptionLabel, subscriptionOptions } from '../filterOptions'
import { formatDate } from '../format'
import { useDebounced } from '../useDebounced'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'

function useSourceOptions(id: string) {
  return useQuery({ queryKey: ['source-filters', id], queryFn: () => api.sourceFilters(id) }).data
}

function Section({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <Box component="section" aria-label={title} sx={{ mb: 4 }}>
      <Typography variant="h2" component="h2" sx={{ mb: 1.5 }}>
        {title}
      </Typography>
      {children}
    </Box>
  )
}

export function AdvisorView() {
  usePageTitle('Advisor')
  const id = useSessionId()
  const o = useSourceOptions(id)
  const columns = useMemo<ColumnDef<AdvisorRecommendation>[]>(
    () => [
      { id: 'impact', header: 'Impact', cell: ({ row }) => (row.original.impact ? <ImpactChip impact={row.original.impact} /> : '–') },
      { id: 'recommendation_id', header: 'Recommendation', cell: ({ row }) => row.original.description || row.original.recommendationId },
      { id: 'category', header: 'Category', cell: ({ row }) => row.original.category },
      { id: 'name', header: 'Resource', cell: ({ row }) => <ResourceCell id={row.original.resourceId} sessionId={id} /> },
      { id: 'type', header: 'Type', cell: ({ row }) => row.original.type },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
    ],
    [id],
  )
  return (
    <SourceList
      sessionId={id}
      resource="advisor"
      label="Azure Advisor recommendations"
      columns={columns}
      fetch={api.advisor}
      filters={[
        { param: 'impact', label: 'Impact', options: o?.advisorImpacts },
        { param: 'category', label: 'Category', options: o?.advisorCategories },
        { param: 'type', label: 'Type', options: o?.advisorTypes },
        { param: 'subscriptionId', label: 'Subscription', options: subscriptionOptions(o?.subscriptions) },
      ]}
    />
  )
}

export function DefenderView() {
  usePageTitle('Defender')
  const id = useSessionId()
  const o = useSourceOptions(id)
  const subs = subscriptionOptions(o?.subscriptions)
  const plans = useMemo<ColumnDef<DefenderPlan>[]>(
    () => [
      { id: 'name', header: 'Plan', cell: ({ row }) => row.original.name },
      { id: 'tier', header: 'Tier', cell: ({ row }) => row.original.tier },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
    ],
    [id],
  )
  const recs = useMemo<ColumnDef<DefenderRecommendation>[]>(
    () => [
      { id: 'severity', header: 'Severity', cell: ({ row }) => (row.original.severity ? <ImpactChip impact={row.original.severity} /> : '–') },
      {
        id: 'recommendation_name',
        header: 'Recommendation',
        cell: ({ row }) =>
          row.original.portalLink ? (
            <Link href={row.original.portalLink} target="_blank" rel="noopener noreferrer">
              {row.original.recommendationName}
            </Link>
          ) : (
            row.original.recommendationName
          ),
      },
      { id: 'category', header: 'Category', cell: ({ row }) => row.original.category },
      { id: 'resource_name', header: 'Resource', cell: ({ row }) => <ResourceCell id={row.original.resourceId} sessionId={id} /> },
      { id: 'resource_type', header: 'Type', cell: ({ row }) => row.original.resourceType },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
    ],
    [id],
  )
  return (
    <>
      <Section title="Defender plans">
        <SourceList
          sessionId={id}
          resource="defender-plans"
          label="Defender for Cloud plans"
          columns={plans}
          fetch={api.defenderPlans}
          urlPrefix="plans."
          filters={[
            { param: 'tier', label: 'Tier', options: o?.defenderTiers },
            { param: 'subscriptionId', label: 'Subscription', options: subs },
          ]}
        />
      </Section>
      <Section title="Defender recommendations">
        <SourceList
          sessionId={id}
          resource="defender-recommendations"
          label="Defender for Cloud recommendations"
          columns={recs}
          fetch={api.defenderRecommendations}
          urlPrefix="rec."
          filters={[
            { param: 'severity', label: 'Severity', options: o?.defenderSeverities },
            { param: 'category', label: 'Category', options: o?.defenderCategories },
            { param: 'resourceType', label: 'Resource type', options: o?.defenderResourceTypes },
            { param: 'subscriptionId', label: 'Subscription', options: subs },
          ]}
        />
      </Section>
    </>
  )
}

export function PolicyView() {
  usePageTitle('Policy')
  const id = useSessionId()
  const o = useSourceOptions(id)
  const columns = useMemo<ColumnDef<PolicyResult>[]>(
    () => [
      { id: 'compliance_state', header: 'State', cell: ({ row }) => row.original.complianceState },
      { id: 'policy_name', header: 'Policy', cell: ({ row }) => row.original.policyDisplayName },
      { id: 'name', header: 'Resource', cell: ({ row }) => <ResourceCell id={row.original.resourceId} sessionId={id} /> },
      { id: 'type', header: 'Type', cell: ({ row }) => row.original.type },
      { id: 'resource_group', header: 'Resource group', cell: ({ row }) => row.original.resourceGroup },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
      { id: 'time_stamp', header: 'Evaluated', cell: ({ row }) => formatDate(row.original.timeStamp) },
    ],
    [id],
  )
  return (
    <SourceList
      sessionId={id}
      resource="policy"
      label="Azure Policy results"
      columns={columns}
      fetch={api.policy}
      filters={[
        { param: 'complianceState', label: 'State', options: o?.policyStates },
        { param: 'policy', label: 'Policy', options: o?.policyNames },
        { param: 'type', label: 'Type', options: o?.policyTypes },
        { param: 'subscriptionId', label: 'Subscription', options: subscriptionOptions(o?.subscriptions) },
      ]}
    />
  )
}

export function ArcSqlView() {
  usePageTitle('Arc SQL')
  const id = useSessionId()
  const o = useSourceOptions(id)
  const columns = useMemo<ColumnDef<ArcSQLInstance>[]>(
    () => [
      { id: 'server', header: 'Server', cell: ({ row }) => row.original.azureArcServer },
      { id: 'instance', header: 'Instance', cell: ({ row }) => row.original.sqlInstance },
      { id: 'status', header: 'Status', cell: ({ row }) => row.original.status },
      { id: 'version', header: 'Version', cell: ({ row }) => row.original.version },
      { id: 'edition', header: 'Edition', cell: ({ row }) => row.original.edition },
      { id: 'license', header: 'License', cell: ({ row }) => row.original.license || '–' },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
    ],
    [id],
  )
  return (
    <SourceList
      sessionId={id}
      resource="arc-sql"
      label="Arc-enabled SQL Server instances"
      columns={columns}
      fetch={api.arcSql}
      filters={[
        { param: 'status', label: 'Status', options: o?.arcStatuses },
        { param: 'edition', label: 'Edition', options: o?.arcEditions },
        { param: 'subscriptionId', label: 'Subscription', options: subscriptionOptions(o?.subscriptions) },
      ]}
    />
  )
}

export function formatMoney(value: number, currency: string): string {
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency }).format(value)
  } catch {
    return `${value.toFixed(2)} ${currency}`
  }
}

type Bucket = CostSummary['currencies'][number]['byService'][number]

function Buckets({ title, items, currency, label }: { title: string; items: Bucket[]; currency: string; label?: (b: Bucket) => string }) {
  return (
    <TableContainer>
      <Table size="small" aria-label={title}>
        <TableHead>
          <TableRow>
            <TableCell>{title}</TableCell>
            <TableCell align="right">Cost</TableCell>
          </TableRow>
        </TableHead>
        <TableBody>
          {items.slice(0, 8).map((b) => (
            <TableRow key={b.key}>
              <TableCell>{label ? label(b) : b.name || b.key}</TableCell>
              <TableCell align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>
                {formatMoney(b.total, currency)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableContainer>
  )
}

function CostSummaryPanel({ summary, subscriptions }: { summary: CostSummary; subscriptions?: SourceFilterOptions['subscriptions'] }) {
  if (summary.currencies.length === 0) return null
  return (
    <Box sx={{ display: 'grid', gap: 2, mb: 3 }}>
      {summary.currencies.map((c) => (
        <Paper key={c.currency} variant="outlined" sx={{ p: 2 }}>
          <Typography variant="body2" color="text.secondary">
            Total ({c.currency})
          </Typography>
          <Typography variant="h2" component="p" sx={{ fontVariantNumeric: 'tabular-nums', mb: 1 }}>
            {formatMoney(c.total, c.currency)}
          </Typography>
          <Box sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' } }}>
            <Buckets title="By service" items={c.byService} currency={c.currency} />
            <Buckets title="By subscription" items={c.bySubscription} currency={c.currency} label={(b) => b.name || subscriptionLabel(subscriptions, b.key)} />
          </Box>
        </Paper>
      ))}
    </Box>
  )
}

export function CostsView() {
  usePageTitle('Costs')
  const id = useSessionId()
  const o = useSourceOptions(id)
  const [ui] = useSourceFilters(['service', 'subscriptionId'])
  const { service, subscriptionId, search } = ui
  const filters = useMemo<SourceFilters>(
    () => ({ service: String(service), subscriptionId: String(subscriptionId), search: String(search) }),
    [service, subscriptionId, search],
  )
  const debounced = useDebounced(filters)
  const summary = useQuery({ queryKey: ['cost-summary', id, debounced], queryFn: () => api.costSummary(id, debounced) })
  const columns = useMemo<ColumnDef<CostItem>[]>(
    () => [
      { id: 'service', header: 'Service', cell: ({ row }) => row.original.serviceName },
      { id: 'value', header: 'Cost', cell: ({ row }) => formatMoney(Number(row.original.value), row.original.currency) },
      { id: 'subscription_id', header: 'Subscription', cell: ({ row }) => <SubscriptionCell id={row.original.subscriptionId} name={row.original.subscriptionName} sessionId={id} /> },
      { id: 'period', header: 'Period', enableSorting: false, cell: ({ row }) => `${formatDate(row.original.from)} – ${formatDate(row.original.to)}` },
    ],
    [id],
  )
  return (
    <>
      {summary.error ? <ErrorState error={summary.error} /> : summary.data && <CostSummaryPanel summary={summary.data} subscriptions={o?.subscriptions} />}
      <SourceList
        sessionId={id}
        resource="costs"
        label="Cost items"
        columns={columns}
        fetch={api.costs}
        filters={[
          { param: 'service', label: 'Service', options: o?.costServices },
          { param: 'subscriptionId', label: 'Subscription', options: subscriptionOptions(o?.subscriptions) },
        ]}
      />
    </>
  )
}
