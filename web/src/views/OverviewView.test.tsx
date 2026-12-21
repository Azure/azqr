import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { OverviewView } from './OverviewView'

const overview = {
  aggregates: {
    resources: 3,
    impactedResources: 2,
    recommendationsFound: 4,
    impactedByImpact: [{ key: 'High', count: 2 }],
    impactedByCategory: [{ key: 'Security', count: 2 }],
    impactedByType: [{ key: 'microsoft.storage/storageaccounts', count: 2 }],
    impactedBySubscription: [{ key: 'sub-1', count: 2 }],
    resourcesByType: [{ key: 'microsoft.storage/storageaccounts', count: 3 }],
    resourcesByLocation: [{ key: 'westeurope', count: 3 }],
    topRecommendations: [],
  },
  session: { id: 's1', status: 'completed' },
  stages: [],
  sourceCounts: { advisor: 0, defenderPlans: 0, defenderRecommendations: 0, policy: 0, arcSql: 0, cost: 0, plugins: 0 },
}

afterEach(() => vi.unstubAllGlobals())

describe('OverviewView', () => {
  it('shows resource and subscription breakdowns that drill into filtered lists', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        const body = url.includes('/filters') ? { subscriptions: [{ id: 'sub-1', name: 'Production' }] } : overview
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
      }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/sessions/s1']}>
          <Routes>
            <Route path="sessions/:id/*" element={<OverviewView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    const bySub = await screen.findByRole('region', { name: 'Impacted resources by subscription' })
    expect(await within(bySub).findByRole('link', { name: 'Production' })).toHaveAttribute('href', '/sessions/s1/recommendations?subscriptionId=sub-1')
    expect(within(screen.getByRole('region', { name: 'Resources by type' })).getByRole('link', { name: 'microsoft.storage/storageaccounts' })).toHaveAttribute(
      'href',
      '/sessions/s1/resources?type=microsoft.storage%2Fstorageaccounts',
    )
    expect(within(screen.getByRole('region', { name: 'Resources by location' })).getByRole('link', { name: 'westeurope' })).toHaveAttribute(
      'href',
      '/sessions/s1/resources?location=westeurope',
    )
    expect(within(screen.getByRole('region', { name: 'Impacted resources by impact' })).getByRole('link', { name: 'High' })).toHaveAttribute(
      'href',
      '/sessions/s1/recommendations?impact=High',
    )
  })

  it('shows deltas against the previous scan, the posture score and the scope trend', async () => {
    const withHistory = {
      ...overview,
      session: { id: 's2', status: 'completed', scopeId: 'scope-1' },
      previousSessionId: 's1',
      delta: { resources: 1, impactedResources: -2, recommendationsFound: 3, impactedHigh: 0, impactedMedium: 0, impactedLow: 0 },
      score: { overall: 33.3, healthyResources: 1, totalResources: 3, byCategory: [{ category: 'Security', score: 66.7, unhealthyResources: 1 }] },
    }
    const point = (sessionId: string) => ({
      sessionId,
      startedAt: '2026-01-01T00:00:00Z',
      status: 'completed',
      counts: { resources: 3, impactedResources: 2, impactedHigh: 2, impactedMedium: 0, impactedLow: 0 },
    })
    const fetchMock = vi.fn((url: string) => {
      const body = url.includes('/filters') ? {} : url.includes('/trends') ? [point('s1'), point('s2')] : withHistory
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    })
    vi.stubGlobal('fetch', fetchMock)
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/sessions/s2']}>
          <Routes>
            <Route path="sessions/:id/*" element={<OverviewView />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    )
    const fewer = await screen.findByRole('link', { name: '−2 fewer since previous scan' })
    expect(fewer).toHaveAttribute('href', '/compare?source=s1&target=s2')
    expect(screen.getByRole('link', { name: '+3 more since previous scan' })).toHaveAttribute('href', '/compare?source=s1&target=s2')
    expect(screen.getByRole('link', { name: '+1 more since previous scan' })).toBeInTheDocument()

    expect(screen.getByText('Posture score')).toBeInTheDocument()
    expect(screen.getByText('33.3%')).toBeInTheDocument()
    expect(screen.getByText('1 of 3 discovered resources have no findings')).toBeInTheDocument()
    const byCategory = screen.getByRole('region', { name: 'Posture score by category' })
    expect(within(byCategory).getByText('66.7%')).toBeInTheDocument()
    expect(within(byCategory).getByRole('link', { name: 'Security' })).toHaveAttribute('href', '/sessions/s2/recommendations?category=Security')

    const trend = await screen.findByRole('region', { name: 'Impacted resources trend' })
    expect(within(trend).getByRole('link', { name: 'All sessions of this scope' })).toHaveAttribute('href', '/?scope=scope-1&trend=impact')
    expect(fetchMock).toHaveBeenCalledWith(expect.stringContaining('/trends?scope=scope-1'), expect.anything())
  })
})
