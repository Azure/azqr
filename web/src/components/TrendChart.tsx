import { useId, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { useTheme } from '@mui/material/styles'
import { Box, Button, Link, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'
import type { TrendPoint } from '../api/client'

const W = 640
const H = 200
const PAD = { l: 40, r: 12, t: 12, b: 24 }

export type TrendMode = 'total' | 'impact'

interface Series {
  key: string
  label: string
  colour: string
  dash?: string
  value: (p: TrendPoint) => number
}

// Impacted resources over time, either as one total line or per impact level. Lines differ by dash
// pattern and are labelled in the legend, so the chart does not rely on colour alone. Each session is
// one keyboard-focusable point labelled with every series value, and the data is also offered as a table.
export function TrendChart({ points, mode = 'total' }: { points: TrendPoint[]; mode?: TrendMode }) {
  const theme = useTheme()
  const tableId = useId()
  const [showTable, setShowTable] = useState(false)
  const level = (name: 'High' | 'Medium' | 'Low', count: 'impactedHigh' | 'impactedMedium' | 'impactedLow') => (p: TrendPoint) =>
    p.byImpact?.[name] ?? p.counts[count]
  const series: Series[] =
    mode === 'impact'
      ? [
          { key: 'high', label: 'High', colour: theme.palette.error.main, value: level('High', 'impactedHigh') },
          { key: 'medium', label: 'Medium', colour: theme.palette.warning.main, dash: '6 3', value: level('Medium', 'impactedMedium') },
          { key: 'low', label: 'Low', colour: theme.palette.success.main, dash: '2 3', value: level('Low', 'impactedLow') },
        ]
      : [{ key: 'total', label: 'Impacted resources', colour: theme.palette.primary.main, value: (p) => p.counts.impactedResources }]

  if (points.length < 2) {
    return <Typography color="text.secondary">At least two sessions of this scope are needed to show a trend.</Typography>
  }
  const max = Math.max(1, ...points.flatMap((p) => series.map((s) => s.value(p))))
  const x = (i: number) => PAD.l + (i / (points.length - 1)) * (W - PAD.l - PAD.r)
  const y = (v: number) => H - PAD.b - (v / max) * (H - PAD.t - PAD.b)
  const summary = `Impacted resources over ${points.length} sessions. Latest: ${series
    .map((s) => `${s.label} ${s.value(points[points.length - 1])}`)
    .join(', ')}.`
  const when = (p: TrendPoint) => new Date(p.startedAt).toLocaleString()
  const pointLabel = (p: TrendPoint) => `${when(p)}: ${series.map((s) => `${s.label} ${s.value(p)}`).join(', ')}`
  const band = Math.min(16, (W - PAD.l - PAD.r) / (points.length - 1))

  return (
    <Box>
      <Box
        component="svg"
        viewBox={`0 0 ${W} ${H}`}
        role="group"
        aria-label={summary}
        sx={{
          width: '100%',
          maxHeight: 260,
          display: 'block',
          '& .trend-point': { outline: 'none' },
          '& .trend-point:focus-visible .trend-ring': { stroke: theme.palette.text.primary },
        }}
      >
        <line x1={PAD.l} x2={W - PAD.r} y1={y(0)} y2={y(0)} stroke={theme.palette.divider} />
        <line x1={PAD.l} x2={W - PAD.r} y1={y(max)} y2={y(max)} stroke={theme.palette.divider} strokeDasharray="2 4" />
        <text x={PAD.l - 6} y={y(max) + 4} textAnchor="end" fontSize="11" fill={theme.palette.text.secondary}>
          {max}
        </text>
        <text x={PAD.l - 6} y={y(0) + 4} textAnchor="end" fontSize="11" fill={theme.palette.text.secondary}>
          0
        </text>
        <text x={PAD.l} y={H - 6} fontSize="11" fill={theme.palette.text.secondary}>
          {new Date(points[0].startedAt).toLocaleDateString()}
        </text>
        <text x={W - PAD.r} y={H - 6} textAnchor="end" fontSize="11" fill={theme.palette.text.secondary}>
          {new Date(points[points.length - 1].startedAt).toLocaleDateString()}
        </text>
        {series.map((s) => (
          <g key={s.key} aria-hidden>
            <polyline
              fill="none"
              stroke={s.colour}
              strokeWidth={2.25}
              strokeDasharray={s.dash}
              points={points.map((p, i) => `${x(i)},${y(s.value(p))}`).join(' ')}
            />
            {points.map((p, i) => (
              <circle key={p.sessionId} cx={x(i)} cy={y(s.value(p))} r={2.75} fill={s.colour} />
            ))}
          </g>
        ))}
        {points.map((p, i) => (
          <g key={p.sessionId} className="trend-point" tabIndex={0} role="img" aria-label={pointLabel(p)}>
            <title>{pointLabel(p)}</title>
            <rect
              className="trend-ring"
              x={x(i) - band / 2}
              y={PAD.t - 4}
              width={band}
              height={H - PAD.t - PAD.b + 8}
              rx={4}
              fill="transparent"
              stroke="transparent"
              strokeWidth={2}
            />
          </g>
        ))}
      </Box>
      <Box sx={{ display: 'flex', gap: 2, flexWrap: 'wrap', mt: 0.5 }} aria-hidden>
        {series.map((s) => (
          <Typography key={s.key} variant="body2" sx={{ display: 'flex', alignItems: 'center', gap: 0.75 }}>
            <svg width="28" height="8" aria-hidden>
              <line x1="0" x2="28" y1="4" y2="4" stroke={s.colour} strokeWidth="2.5" strokeDasharray={s.dash} />
            </svg>
            {s.label}
          </Typography>
        ))}
      </Box>
      <Button size="small" sx={{ mt: 1 }} aria-expanded={showTable} aria-controls={showTable ? tableId : undefined} onClick={() => setShowTable((v) => !v)}>
        {showTable ? 'Hide table' : 'Show as table'}
      </Button>
      {showTable && (
        <TableContainer id={tableId} sx={{ mt: 1 }}>
          <Table size="small" aria-label="Trend data">
            <TableHead>
              <TableRow>
                <TableCell>Date</TableCell>
                <TableCell>Session</TableCell>
                {series.map((s) => (
                  <TableCell key={s.key} align="right">
                    {s.label}
                  </TableCell>
                ))}
              </TableRow>
            </TableHead>
            <TableBody>
              {points.map((p) => (
                <TableRow key={p.sessionId}>
                  <TableCell>{when(p)}</TableCell>
                  <TableCell>
                    <Link component={RouterLink} to={`/sessions/${encodeURIComponent(p.sessionId)}`}>
                      {p.sessionId}
                    </Link>
                  </TableCell>
                  {series.map((s) => (
                    <TableCell key={s.key} align="right" sx={{ fontVariantNumeric: 'tabular-nums' }}>
                      {s.value(p)}
                    </TableCell>
                  ))}
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableContainer>
      )}
    </Box>
  )
}
