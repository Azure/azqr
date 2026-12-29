import { useState, type ReactNode } from 'react'
import { Link as RouterLink, useSearchParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Box, Chip, Link, Paper, Stack, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'
import { api, type AdvisorRecommendation, type DefenderRecommendation, type PolicyResult, type Recommendation } from '../api/client'
import { ComplianceChip, ErrorState, ImpactChip, Loading } from '../components/common'
import { formatDate, lastSegment } from '../format'
import { RecommendationDrawer } from './RecommendationsView'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'

// portalUrl links a resource ID to the Azure portal; masked IDs have no real subscription and get no link.
function portalUrl(id: string): string | undefined {
  return /^\/subscriptions\/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\//i.test(id) ? `https://portal.azure.com/#@/resource${id}` : undefined
}

function Field({ label, value, wide, oneLine, href }: { label: string; value?: string | number; wide?: boolean; oneLine?: boolean; href?: string }) {
  if (value === undefined || value === '') return null
  return (
    <Box sx={wide ? { gridColumn: '1 / -1', minWidth: 0 } : undefined}>
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Typography title={oneLine ? String(value) : undefined} sx={oneLine ? { whiteSpace: 'nowrap', overflowX: 'auto' } : { wordBreak: 'break-all' }}>
        {href ? (
          <Link href={href} target="_blank" rel="noopener noreferrer">
            {value}
          </Link>
        ) : (
          value
        )}
      </Typography>
    </Box>
  )
}

type Column<T> = { header: string; cell: (row: T) => ReactNode }

function SourceSection<T>({ title, rows, columns, rowKey, empty }: { title: string; rows: T[]; columns: Column<T>[]; rowKey: (row: T, i: number) => string; empty: string }) {
  return (
    <Paper variant="outlined">
      <Typography variant="h3" component="h3" sx={{ p: 2, pb: 1 }}>
        {title} ({rows.length})
      </Typography>
      <TableContainer>
        <Table size="small" aria-label={`${title} for this resource`}>
          <TableHead>
            <TableRow>
              {columns.map((c) => (
                <TableCell key={c.header}>{c.header}</TableCell>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {rows.map((row, i) => (
              <TableRow key={rowKey(row, i)}>
                {columns.map((c) => (
                  <TableCell key={c.header}>{c.cell(row)}</TableCell>
                ))}
              </TableRow>
            ))}
            {rows.length === 0 && (
              <TableRow>
                <TableCell colSpan={columns.length}>
                  <Typography color="text.secondary">{empty}</Typography>
                </TableCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </Paper>
  )
}

const impactCell = (impact?: string) => (impact ? <ImpactChip impact={impact} /> : '–')

const advisorColumns: Column<AdvisorRecommendation>[] = [
  { header: 'Impact', cell: (a) => impactCell(a.impact) },
  { header: 'Recommendation', cell: (a) => a.description || a.recommendationId },
  { header: 'Category', cell: (a) => a.category },
]

const defenderColumns: Column<DefenderRecommendation>[] = [
  { header: 'Severity', cell: (d) => impactCell(d.severity) },
  {
    header: 'Recommendation',
    cell: (d) =>
      d.portalLink ? (
        <Link href={d.portalLink} target="_blank" rel="noopener noreferrer">
          {d.recommendationName}
        </Link>
      ) : (
        d.recommendationName
      ),
  },
  { header: 'Category', cell: (d) => d.category },
]

const policyColumns: Column<PolicyResult>[] = [
  { header: 'State', cell: (p) => <ComplianceChip state={p.complianceState} /> },
  { header: 'Policy', cell: (p) => p.policyDisplayName },
  { header: 'Evaluated', cell: (p) => formatDate(p.timeStamp) },
]

export function ResourceDetailView() {
  usePageTitle('Resource')
  const id = useSessionId()
  const [params] = useSearchParams()
  const resourceId = params.get('resourceId') ?? ''
  const [open, setOpen] = useState<Recommendation | null>(null)
  const base = `/sessions/${encodeURIComponent(id)}`

  const detail = useQuery({ queryKey: ['resource-detail', id, resourceId], queryFn: () => api.resourceDetail(id, resourceId), enabled: !!resourceId })

  if (!resourceId) return <ErrorState error={new Error('No resource selected.')} />
  if (detail.error) return <ErrorState error={detail.error} />
  if (!detail.data) return <Loading />
  const { resource: r, advisor, defender, policy } = detail.data
  // The service may have fallen back to the parent of the requested child resource.
  const resolvedId = detail.data.resourceId || resourceId
  // SLA results report a value rather than a finding, so they get their own section.
  const isSla = (rec: Recommendation) => rec.category.toLowerCase() === 'sla'
  const recommendations = detail.data.recommendations.filter((rec) => !isSla(rec))
  const slas = detail.data.recommendations.filter(isSla)
  const first = detail.data.recommendations[0]
  const tags = Object.entries(r?.tags ?? {})

  return (
    <Stack spacing={2}>
      <Typography variant="h2" component="h2">
        {r?.name ?? first?.name ?? lastSegment(resolvedId)}
      </Typography>
      <Paper variant="outlined" sx={{ p: 2, display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr', md: 'repeat(3, 1fr)' } }}>
        <Field label="Resource ID" value={resolvedId} wide oneLine href={portalUrl(resolvedId)} />
        <Field label="Type" value={r?.type ?? first?.resourceType} />
        <Field label="Resource group" value={r?.resourceGroup ?? first?.resourceGroup} />
        <Field label="Subscription" value={r?.subscriptionId ?? first?.subscriptionId} />
        <Field label="Location" value={r?.location} />
        <Field label="SKU" value={[r?.skuTier, r?.skuName].filter(Boolean).join(' ')} />
        <Field label="Kind" value={r?.kind} />
        <Field label="SLA" value={r?.sla} />
        {tags.length > 0 && (
          <Box sx={{ gridColumn: '1 / -1' }}>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 0.5 }}>
              Tags
            </Typography>
            <Stack direction="row" useFlexGap spacing={1} sx={{ flexWrap: 'wrap' }}>
              {tags.map(([k, v]) => (
                <Chip key={k} variant="outlined" size="small" label={`${k}=${v}`} sx={{ borderColor: 'grey.600', maxWidth: '100%' }} />
              ))}
            </Stack>
          </Box>
        )}
      </Paper>
      {slas.length > 0 && (
        <Paper variant="outlined">
          <Typography variant="h3" component="h3" sx={{ p: 2, pb: 1 }}>
            SLA
          </Typography>
          <TableContainer>
            <Table size="small" aria-label="Reported SLA for this resource">
              <TableHead>
                <TableRow>
                  <TableCell>Service</TableCell>
                  <TableCell>Reported SLA</TableCell>
                </TableRow>
              </TableHead>
              <TableBody>
                {slas.map((rec) => (
                  <TableRow key={`${rec.recommendationId}-${rec.source}`}>
                    <TableCell>{rec.recommendation}</TableCell>
                    <TableCell>{rec.params?.join(' · ') || '–'}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableContainer>
        </Paper>
      )}
      <Paper variant="outlined">
        <Typography variant="h3" component="h3" sx={{ p: 2, pb: 1 }}>
          Recommendations ({recommendations.length})
        </Typography>
        <TableContainer>
          <Table size="small" aria-label="Recommendations for this resource">
            <TableHead>
              <TableRow>
                <TableCell>Impact</TableCell>
                <TableCell>Recommendation</TableCell>
                <TableCell>Category</TableCell>
                <TableCell>Source</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {recommendations.map((rec) => (
                <TableRow key={`${rec.recommendationId}-${rec.source}`} hover sx={{ cursor: 'pointer' }} onClick={() => setOpen(rec)}>
                  <TableCell>
                    <ImpactChip impact={rec.impact} />
                  </TableCell>
                  <TableCell>
                    <Link component="button" type="button" onClick={() => setOpen(rec)} sx={{ textAlign: 'left' }}>
                      {rec.recommendation}
                    </Link>
                  </TableCell>
                  <TableCell>{rec.category}</TableCell>
                  <TableCell>{rec.source}</TableCell>
                </TableRow>
              ))}
              {recommendations.length === 0 && (
                <TableRow>
                  <TableCell colSpan={4}>
                    <Typography color="text.secondary">No recommendations for this resource.</Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
      </Paper>
      <SourceSection
        title="Advisor"
        rows={advisor}
        columns={advisorColumns}
        rowKey={(a) => a.recommendationId}
        empty="No Advisor recommendations for this resource."
      />
      <SourceSection
        title="Defender"
        rows={defender}
        columns={defenderColumns}
        rowKey={(d, i) => `${d.recommendationName}-${i}`}
        empty="No Defender recommendations for this resource."
      />
      <SourceSection
        title="Policy"
        rows={policy}
        columns={policyColumns}
        rowKey={(p, i) => `${p.policyAssignmentId}-${i}`}
        empty="No Azure Policy results for this resource."
      />
      <Link component={RouterLink} to={`${base}/resources`}>
        Back to resources
      </Link>
      <RecommendationDrawer rec={open} base={base} onClose={() => setOpen(null)} />
    </Stack>
  )
}
