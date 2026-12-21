// Generic helpers for plugin result tables. Plugins define their own columns, so nothing
// here knows a specific plugin.

export interface Sort {
  col: number
  desc: boolean
}

// "ResourceID", "resource_id" and "resourceId" all read as words.
export function readableHeader(name: string): string {
  const spaced = name
    .replace(/[_-]+/g, ' ')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/([A-Z]+)([A-Z][a-z])/g, '$1 $2')
    .trim()
  return spaced ? spaced.charAt(0).toUpperCase() + spaced.slice(1) : name
}

export function isHttpUrl(v: string): boolean {
  if (!/^https?:\/\//i.test(v)) return false
  try {
    const u = new URL(v)
    return u.protocol === 'http:' || u.protocol === 'https:'
  } catch {
    return false
  }
}

export type Tone = 'success' | 'warning' | 'error' | 'default'

const tones: Record<string, Tone> = {
  ok: 'success', yes: 'success', true: 'success', available: 'success', supported: 'success', compliant: 'success', healthy: 'success',
  warning: 'warning', warn: 'warning', partial: 'warning', limited: 'warning', 'no data': 'warning',
  error: 'error', failed: 'error', no: 'error', false: 'error', unavailable: 'error', unsupported: 'error', critical: 'error',
}

// Only short, status-like values become badges; longer text stays plain.
export function statusTone(v: string): Tone | undefined {
  return v.length <= 12 || v.toLowerCase() === 'no data' ? tones[v.trim().toLowerCase()] : undefined
}

export const maxDropdownValues = 12

export function distinctValues(rows: string[][], col: number, limit = maxDropdownValues): string[] | undefined {
  const set = new Set<string>()
  for (const r of rows) {
    set.add(r[col] ?? '')
    if (set.size > limit) return undefined
  }
  return [...set].sort((a, b) => a.localeCompare(b))
}

export type ColumnFilter = { kind: 'dropdown'; options: string[] } | { kind: 'search' }

// Plugins declare a filter per column ("dropdown", "search" or "none"). A column the plugin does
// not declare (empty) falls back to a dropdown when it has few distinct values, otherwise none.
export function columnFilters(rows: string[][], declared: readonly string[]): Map<number, ColumnFilter> {
  const out = new Map<number, ColumnFilter>()
  declared.forEach((d, i) => {
    if (d === 'search') {
      out.set(i, { kind: 'search' })
    } else if (d === 'dropdown') {
      const options = distinctValues(rows, i, Infinity)!.filter((v) => v !== '')
      if (options.length > 0) out.set(i, { kind: 'dropdown', options })
    } else if (d === '') {
      const options = distinctValues(rows, i)
      if (options && options.length > 1) out.set(i, { kind: 'dropdown', options: options.filter((v) => v !== '') })
    }
  })
  return out
}

export function filterRows(rows: string[][], search: string, columnFilters: Record<number, string>, dropdownCols: ReadonlySet<number>): string[][] {
  const needle = search.trim().toLowerCase()
  const active = Object.entries(columnFilters).filter(([, v]) => v !== '')
  return rows.filter((r) => {
    if (needle && !r.some((c) => c.toLowerCase().includes(needle))) return false
    return active.every(([i, v]) => {
      const cell = r[Number(i)] ?? ''
      return dropdownCols.has(Number(i)) ? cell === v : cell.toLowerCase().includes(v.toLowerCase())
    })
  })
}

// Numbers sort numerically, everything else with locale-aware natural order.
export function sortRows(rows: string[][], sort?: Sort): string[][] {
  if (!sort) return rows
  const dir = sort.desc ? -1 : 1
  return [...rows].sort((a, b) => {
    const x = a[sort.col] ?? ''
    const y = b[sort.col] ?? ''
    const nx = Number(x)
    const ny = Number(y)
    if (x !== '' && y !== '' && !Number.isNaN(nx) && !Number.isNaN(ny)) return (nx - ny) * dir
    return x.localeCompare(y, undefined, { numeric: true, sensitivity: 'base' }) * dir
  })
}

const numericCell = /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/

// Neutralizes spreadsheet formula injection: text starting with a formula trigger gets a
// leading quote. Plain decimal numbers such as "-5" are left as they are.
export function safeCsvValue(v: string): string {
  return /^[=+\-@\t\r]/.test(v) && !numericCell.test(v) ? `'${v}` : v
}

function csvCell(raw: string): string {
  const v = safeCsvValue(raw)
  return /[",\r\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v
}

export function toCsv(columns: string[], rows: string[][]): string {
  return [columns, ...rows].map((r) => r.map(csvCell).join(',')).join('\r\n') + '\r\n'
}
