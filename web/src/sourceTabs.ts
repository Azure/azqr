import type { SourceCounts } from './api/client'

export const sourceTabs = [
  { value: 'advisor', label: 'Advisor', path: 'advisor', count: (c: SourceCounts) => c.advisor },
  { value: 'defender', label: 'Defender', path: 'defender', count: (c: SourceCounts) => c.defenderPlans + c.defenderRecommendations },
  { value: 'policy', label: 'Policy', path: 'policy', count: (c: SourceCounts) => c.policy },
  { value: 'arc-sql', label: 'Arc SQL', path: 'arc-sql', count: (c: SourceCounts) => c.arcSql },
  { value: 'costs', label: 'Costs', path: 'costs', count: (c: SourceCounts) => c.cost },
  { value: 'plugins', label: 'Plugins', path: 'plugins', count: (c: SourceCounts) => c.plugins },
] as const
