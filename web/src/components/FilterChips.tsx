import { useEffect, useRef } from 'react'
import { Box, Button, Chip } from '@mui/material'

export interface ActiveFilter {
  // key is the filter (URL) key; value is one selected value of it.
  key: string
  // label names the filter, e.g. "Impact".
  label: string
  value: string
  // valueLabel is shown instead of value when set, e.g. a subscription name.
  valueLabel?: string
}

// FilterChips shows one removable chip per active filter value plus "Clear all". Chips delete
// with Backspace/Delete. After a removal focus moves to the next chip, or to fallbackFocus when
// none is left. It renders nothing when no filter is active.
export function FilterChips({
  filters,
  onRemove,
  onClearAll,
  fallbackFocus,
}: {
  filters: ActiveFilter[]
  onRemove: (f: ActiveFilter) => void
  onClearAll: () => void
  fallbackFocus?: React.RefObject<HTMLElement | null>
}) {
  const chips = useRef<(HTMLDivElement | null)[]>([])
  const pendingFocus = useRef<number | null>(null)

  useEffect(() => {
    const i = pendingFocus.current
    if (i === null) return
    pendingFocus.current = null
    const next = filters.length > 0 ? chips.current[Math.min(i, filters.length - 1)] : fallbackFocus?.current
    next?.focus()
  }, [filters, fallbackFocus])

  if (filters.length === 0) return null
  return (
    <Box role="group" aria-label="Active filters" sx={{ display: 'flex', flexWrap: 'wrap', gap: 1, alignItems: 'center', mb: 2 }}>
      {filters.map((f, i) => (
        <Chip
          key={`${f.key}=${f.value}`}
          ref={(el) => {
            chips.current[i] = el
          }}
          size="small"
          label={`${f.label}: ${f.valueLabel || f.value}`}
          onDelete={() => {
            pendingFocus.current = i
            onRemove(f)
          }}
        />
      ))}
      <Button
        size="small"
        onClick={() => {
          pendingFocus.current = 0
          onClearAll()
        }}
      >
        Clear all
      </Button>
    </Box>
  )
}
