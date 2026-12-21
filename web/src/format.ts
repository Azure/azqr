export function formatDuration(ms?: number): string {
  if (ms === undefined || ms === null) return '–'
  if (ms < 1000) return `${ms} ms`
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s}s`
  const m = Math.floor(s / 60)
  if (m < 60) return `${m}m ${s % 60}s`
  return `${Math.floor(m / 60)}h ${m % 60}m`
}

export function formatDate(iso?: string): string {
  if (!iso) return '–'
  const d = new Date(iso)
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString()
}

// Resource IDs are long; show the last segment with the full ID available on hover.
export function lastSegment(id: string): string {
  const i = id.lastIndexOf('/')
  return i >= 0 ? id.slice(i + 1) : id
}

export const impactRank: Record<string, number> = { High: 0, Medium: 1, Low: 2 }

// sessionName is the session's name, or its start time for sessions recorded before names existed.
export function sessionName(s: { name?: string; startedAt?: string }): string {
  return s.name || formatDate(s.startedAt)
}
