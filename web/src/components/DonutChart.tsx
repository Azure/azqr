import { Box, Typography } from '@mui/material'
import { useTheme } from '@mui/material/styles'

export interface DonutSlice {
  key: string
  label: string
  value: number
}

const SIZE = 160
const R = 62
const STROKE = 26
const CIRC = 2 * Math.PI * R

// DonutChart shows each slice's share of a total with a legend carrying the label, formatted amount
// and percentage, so the chart does not rely on colour alone. Slices beyond maxSlices are merged
// into "Other".
export function DonutChart({
  title,
  slices,
  format,
  maxSlices = 6,
}: {
  title: string
  slices: DonutSlice[]
  format: (v: number) => string
  maxSlices?: number
}) {
  const theme = useTheme()
  const colours = [
    theme.palette.primary.main,
    theme.palette.info.main,
    theme.palette.success.main,
    theme.palette.warning.main,
    theme.palette.error.main,
    theme.palette.secondary.main,
    theme.palette.grey[500],
  ]
  const positive = slices.filter((s) => s.value > 0).sort((a, b) => b.value - a.value)
  const head = positive.slice(0, maxSlices)
  const rest = positive.slice(maxSlices).reduce((n, s) => n + s.value, 0)
  const shown = rest > 0 ? [...head, { key: '__other', label: 'Other', value: rest }] : head
  const total = shown.reduce((n, s) => n + s.value, 0)
  let offset = 0

  return (
    <Box>
      <Typography variant="subtitle2" component="h4" sx={{ mb: 1 }}>
        {title}
      </Typography>
      {total === 0 ? (
        <Typography color="text.secondary">No cost data.</Typography>
      ) : (
        <Box sx={{ display: 'flex', gap: 3, alignItems: 'center', flexWrap: 'wrap' }}>
          <svg width={SIZE} height={SIZE} viewBox={`0 0 ${SIZE} ${SIZE}`} role="img" aria-label={`${title}: ${shown.map((s) => `${s.label} ${format(s.value)}`).join(', ')}`}>
            <g transform={`rotate(-90 ${SIZE / 2} ${SIZE / 2})`}>
              {shown.map((s, i) => {
                const len = (s.value / total) * CIRC
                const el = (
                  <circle
                    key={s.key}
                    cx={SIZE / 2}
                    cy={SIZE / 2}
                    r={R}
                    fill="none"
                    stroke={colours[i % colours.length]}
                    strokeWidth={STROKE}
                    strokeDasharray={`${Math.max(len - (shown.length > 1 ? 1.5 : 0), 0)} ${CIRC}`}
                    strokeDashoffset={-offset}
                  >
                    <title>{`${s.label}: ${format(s.value)}`}</title>
                  </circle>
                )
                offset += len
                return el
              })}
            </g>
          </svg>
          <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, flex: 1, minWidth: 220 }}>
            {shown.map((s, i) => (
              <Box component="li" key={s.key} sx={{ display: 'flex', alignItems: 'center', gap: 1, py: 0.25 }}>
                <Box aria-hidden sx={{ width: 12, height: 12, borderRadius: '50%', flexShrink: 0, bgcolor: colours[i % colours.length] }} />
                <Typography variant="body2" noWrap sx={{ flex: 1 }} title={s.label}>
                  {s.label}
                </Typography>
                <Typography variant="body2" sx={{ fontVariantNumeric: 'tabular-nums' }}>
                  {format(s.value)}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={{ fontVariantNumeric: 'tabular-nums', width: 48, textAlign: 'right' }}>
                  {((s.value / total) * 100).toFixed(1)}%
                </Typography>
              </Box>
            ))}
          </Box>
        </Box>
      )}
    </Box>
  )
}
