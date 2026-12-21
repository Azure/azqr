import { useQuery } from '@tanstack/react-query'
import { api } from '../api/client'
import { subscriptionLabel } from '../filterOptions'

// SubscriptionCell shows a subscription's display name, with the ID as a tooltip. It uses the DTO's
// name when present and otherwise resolves the ID from the session's cached source-filter options.
export function SubscriptionCell({ id, sessionId, name }: { id: string; sessionId: string; name?: string }) {
  const subs = useQuery({ queryKey: ['source-filters', sessionId], queryFn: () => api.sourceFilters(sessionId), enabled: !name }).data?.subscriptions
  if (!id) return <>–</>
  return <span title={id}>{name || subscriptionLabel(subs, id)}</span>
}
