import { Link as RouterLink } from 'react-router-dom'
import { Box, Link, Typography } from '@mui/material'
import type { components } from '../api/schema'

type Count = components['schemas']['Count']

interface Props {
  title: string
  items?: Count[]
  max?: number
  colour?: (key: string) => string | undefined
  // href turns an item's label into a drill-down link; returning undefined leaves it as text.
  href?: (key: string) => string | undefined
  // label maps a key (such as an ID) to display text.
  label?: (key: string) => string
  // scaleMax is the value of a full-width bar; it defaults to the largest count shown.
  scaleMax?: number
  // format renders a count as text, for example as a percentage.
  format?: (count: number) => string
}

// Horizontal bars with the numeric value printed next to each label, so no information is colour-only.
// The list carries the data for assistive technology; the bars themselves are decorative.
export function CountBars({ title, items, max = 8, colour, href, label, scaleMax, format }: Props) {
  const shown = (items ?? []).slice(0, max)
  const top = scaleMax ?? Math.max(1, ...shown.map((i) => i.count))
  return (
    <Box component="section" aria-label={title}>
      <Typography variant="h3" component="h2" sx={{ mb: 1 }}>
        {title}
      </Typography>
      {shown.length === 0 && <Typography color="text.secondary">No data.</Typography>}
      {shown.length > 0 && (
        <Box component="ul" sx={{ listStyle: 'none', m: 0, p: 0, display: 'flex', flexDirection: 'column', gap: 1.25 }}>
          {shown.map((i) => {
            const text = (i.key && label?.(i.key)) || i.key || '(none)'
            const to = i.key ? href?.(i.key) : undefined
            return (
              <Box component="li" key={i.key}>
                <Box sx={{ display: 'flex', justifyContent: 'space-between', gap: 2 }}>
                  {to ? (
                    <Link component={RouterLink} to={to} variant="body2" noWrap title={i.key}>
                      {text}
                    </Link>
                  ) : (
                    <Typography variant="body2" noWrap title={i.key}>
                      {text}
                    </Typography>
                  )}
                  <Typography variant="body2" sx={{ fontVariantNumeric: 'tabular-nums' }}>
                    {format ? format(i.count) : i.count}
                  </Typography>
                </Box>
                <Box aria-hidden sx={{ height: 8, borderRadius: 4, bgcolor: 'action.hover', overflow: 'hidden' }}>
                  <Box sx={{ height: '100%', width: `${(i.count / top) * 100}%`, borderRadius: 4, bgcolor: colour?.(i.key) ?? 'primary.main' }} />
                </Box>
              </Box>
            )
          })}
        </Box>
      )}
    </Box>
  )
}
