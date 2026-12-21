import { Link as RouterLink } from 'react-router-dom'
import { Link } from '@mui/material'
import { lastSegment } from '../format'

const isArmResourceId = (id: string) => id.toLowerCase().startsWith('/subscriptions/') && id.toLowerCase().includes('/providers/')

// ResourceCell links ARM resource IDs to the resource detail page of the given session; anything else stays plain text.
export function ResourceCell({ id, sessionId, label }: { id: string; sessionId: string; label?: string }) {
  const text = label || lastSegment(id)
  if (!isArmResourceId(id) || !sessionId) return <span title={id}>{text}</span>
  return (
    <Link component={RouterLink} to={`/sessions/${encodeURIComponent(sessionId)}/resources/detail?resourceId=${encodeURIComponent(id)}`} title={id}>
      {text}
    </Link>
  )
}
