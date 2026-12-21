import { Link as RouterLink } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Box, Link, Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'
import { useTheme } from '@mui/material/styles'
import { api } from '../api/client'
import { CountBars } from '../components/CountBars'
import { TrendChart } from '../components/TrendChart'
import { ErrorState, ImpactChip, Loading, StatusChip } from '../components/common'
import { formatDuration } from '../format'
import { subscriptionLabel } from '../filterOptions'
import { sourceTabs } from '../sourceTabs'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'

interface Delta {
  value: number
  // lowerIsBetter colours a decrease as good; otherwise the change is neutral.
  lowerIsBetter?: boolean
  href: string
}

// DeltaText states the change in words ("more" or "fewer") as well as with a sign, so colour is never the only cue.
function DeltaText({ value, lowerIsBetter, href }: Delta) {
  const theme = useTheme()
  const text =
    value === 0
      ? 'No change since previous scan'
      : `${value > 0 ? '+' : '−'}${Math.abs(value)} ${value > 0 ? 'more' : 'fewer'} since previous scan`
  const colour =
    !lowerIsBetter || value === 0 ? theme.palette.text.secondary : value < 0 ? theme.palette.success.main : theme.palette.error.main
  return (
    <Link component={RouterLink} to={href} variant="body2" sx={{ color: colour }}>
      {text}
    </Link>
  )
}

function Stat({ label, value, delta, caption }: { label: string; value: number | string | undefined; delta?: Delta; caption?: string }) {
  return (
    <Paper variant="outlined" sx={{ p: 2 }}>
      <Typography variant="body2" color="text.secondary">
        {label}
      </Typography>
      <Typography variant="h2" component="p" sx={{ fontVariantNumeric: 'tabular-nums' }}>
        {value ?? '–'}
      </Typography>
      {caption && (
        <Typography variant="body2" color="text.secondary">
          {caption}
        </Typography>
      )}
      {delta && <DeltaText {...delta} />}
    </Paper>
  )
}

const percent = (n: number) => `${n.toFixed(1)}%`

export function OverviewView() {
  usePageTitle('Overview')
  const id = useSessionId()
  const theme = useTheme()
  const { data, error } = useQuery({ queryKey: ['overview', id], queryFn: () => api.overview(id) })
  const filters = useQuery({ queryKey: ['filters', id], queryFn: () => api.filters(id) })
  const scopeId = data?.session.scopeId ?? ''
  const trends = useQuery({ queryKey: ['trends', scopeId], queryFn: () => api.trends(scopeId), enabled: !!scopeId })
  if (error) return <ErrorState error={error} />
  if (!data) return <Loading />
  const a = data.aggregates
  const impactColour = (k: string) =>
    k === 'High' ? theme.palette.error.main : k === 'Medium' ? theme.palette.warning.main : k === 'Low' ? theme.palette.success.main : undefined
  const base = `/sessions/${encodeURIComponent(id)}`
  const drill = (path: string, param: string) => (key: string) => `${base}/${path}?${new URLSearchParams({ [param]: key })}`
  const subs = filters.data?.subscriptions
  const compare = data.previousSessionId
    ? `/compare?${new URLSearchParams({ source: data.previousSessionId, target: id })}`
    : undefined
  const delta = (value: number | undefined, lowerIsBetter = true): Delta | undefined =>
    compare && value !== undefined ? { value, lowerIsBetter, href: compare } : undefined
  const score = data.score
  const trendPoints = trends.data ?? []

  return (
    <Box sx={{ display: 'grid', gap: 3 }}>
      <Box sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr 1fr', md: 'repeat(4, 1fr)' } }}>
        <Stat label="Resources" value={a.resources} delta={delta(data.delta?.resources, false)} />
        <Stat label="Impacted resources" value={a.impactedResources} delta={delta(data.delta?.impactedResources)} />
        <Stat label="Recommendations found" value={a.recommendationsFound} delta={delta(data.delta?.recommendationsFound)} />
        <Stat
          label="Posture score"
          value={score ? percent(score.overall) : undefined}
          caption={score ? `${score.healthyResources} of ${score.totalResources} discovered resources have no findings` : 'No discovered resources'}
        />
      </Box>

      <Box component="section" aria-label="Additional result sources" sx={{ display: 'grid', gap: 2, gridTemplateColumns: { xs: '1fr 1fr', md: 'repeat(6, 1fr)' } }}>
        {sourceTabs.map((t) => (
          <Paper key={t.value} variant="outlined" sx={{ p: 2 }}>
            <Link component={RouterLink} to={`${base}/${t.path}`} variant="body2">
              {t.label}
            </Link>
            <Typography variant="h2" component="p" sx={{ fontVariantNumeric: 'tabular-nums' }}>
              {t.count(data.sourceCounts)}
            </Typography>
          </Paper>
        ))}
      </Box>

      <Box sx={{ display: 'grid', gap: 3, gridTemplateColumns: { xs: '1fr', md: 'repeat(3, 1fr)' } }}>
        {score && (
          <Paper variant="outlined" sx={{ p: 2 }}>
            <CountBars
              title="Posture score by category"
              items={score.byCategory.map((c) => ({ key: c.category, count: c.score }))}
              scaleMax={100}
              format={percent}
              href={drill('recommendations', 'category')}
            />
            <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
              Share of discovered resources with no finding in the category.
            </Typography>
          </Paper>
        )}
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars title="Impacted resources by impact" items={a.impactedByImpact} colour={impactColour} href={drill('recommendations', 'impact')} />
        </Paper>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars title="Impacted resources by category" items={a.impactedByCategory} href={drill('recommendations', 'category')} />
        </Paper>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars title="Impacted resources by type" items={a.impactedByType} href={drill('recommendations', 'resourceType')} />
        </Paper>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars
            title="Impacted resources by subscription"
            items={a.impactedBySubscription}
            href={drill('recommendations', 'subscriptionId')}
            label={(k) => subscriptionLabel(subs, k)}
          />
        </Paper>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars title="Resources by type" items={a.resourcesByType} href={drill('resources', 'type')} />
        </Paper>
        <Paper variant="outlined" sx={{ p: 2 }}>
          <CountBars title="Resources by location" items={a.resourcesByLocation} href={drill('resources', 'location')} />
        </Paper>
      </Box>

      {trendPoints.length >= 2 && (
        <Paper component="section" aria-label="Impacted resources trend" variant="outlined" sx={{ p: 2 }}>
          <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'baseline', gap: 2, mb: 1 }}>
            <Typography variant="h3" component="h2">
              Impacted resources trend
            </Typography>
            <Link component={RouterLink} to={`/?${new URLSearchParams({ scope: scopeId, trend: 'impact' })}`} variant="body2">
              All sessions of this scope
            </Link>
          </Box>
          <TrendChart points={trendPoints} mode="impact" />
        </Paper>
      )}

      <Paper variant="outlined">
        <Typography variant="h3" component="h2" sx={{ p: 2, pb: 1 }}>
          Top recommendations
        </Typography>
        <TableContainer>
          <Table size="small" aria-label="Top recommendations">
            <TableHead>
              <TableRow>
                <TableCell>Impact</TableCell>
                <TableCell>Recommendation</TableCell>
                <TableCell>Category</TableCell>
                <TableCell>Resource type</TableCell>
                <TableCell align="right">Impacted</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {(a.topRecommendations ?? []).map((r) => (
                <TableRow key={`${r.recommendationId}-${r.resourceType}`}>
                  <TableCell>{r.impact && <ImpactChip impact={r.impact} />}</TableCell>
                  <TableCell>
                    <Link component={RouterLink} to={`${base}/recommendations?recommendationId=${encodeURIComponent(r.recommendationId ?? '')}`}>
                      {r.recommendation}
                    </Link>
                  </TableCell>
                  <TableCell>{r.category}</TableCell>
                  <TableCell>{r.resourceType}</TableCell>
                  <TableCell align="right">{r.impactedResources}</TableCell>
                </TableRow>
              ))}
              {(a.topRecommendations ?? []).length === 0 && (
                <TableRow>
                  <TableCell colSpan={5}>
                    <Typography color="text.secondary">No recommendations in this session.</Typography>
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </TableContainer>
      </Paper>

      <Paper variant="outlined">
        <Typography variant="h3" component="h2" sx={{ p: 2, pb: 1 }}>
          Stages
        </Typography>
        <TableContainer>
          <Table size="small" aria-label="Stage runs">
            <TableHead>
              <TableRow>
                <TableCell>#</TableCell>
                <TableCell>Stage</TableCell>
                <TableCell>Status</TableCell>
                <TableCell>Duration</TableCell>
                <TableCell>Error</TableCell>
              </TableRow>
            </TableHead>
            <TableBody>
              {data.stages.map((s) => (
                <TableRow key={`${s.position}-${s.stageName}`}>
                  <TableCell>{s.position}</TableCell>
                  <TableCell>{s.stageName}</TableCell>
                  <TableCell>
                    <StatusChip status={s.status} />
                  </TableCell>
                  <TableCell>{formatDuration(s.durationMs)}</TableCell>
                  <TableCell>{s.errorMessage}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      </Paper>
    </Box>
  )
}
