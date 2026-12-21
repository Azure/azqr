import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { RecommendationsView } from './RecommendationsView'

const rid = '/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1'
const row = {
  recommendationId: 'st-001',
  recommendation: 'Enable soft delete',
  resourceId: rid,
  resourceType: 'Microsoft.Storage/storageAccounts',
  subscriptionId: 'sub-1',
  resourceGroup: 'rg',
  name: 'st1',
  category: 'Reliability',
  impact: 'High',
  source: 'azqr',
}

function mockApi(calls: string[]) {
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      calls.push(url)
      const body = url.includes('/filters') ? { subscriptions: [{ id: 'sub-1', name: 'Production' }], resourceGroups: ['rg'] } : { items: [row], total: 1, limit: 50, offset: 0 }
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    }),
  )
}

function Search() {
  return <output data-testid="search">{useLocation().search}</output>
}

function renderAt(path: string) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route
            path="sessions/:id/*"
            element={
              <>
                <RecommendationsView />
                <Search />
              </>
            }
          />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => vi.unstubAllGlobals())

describe('RecommendationsView', () => {
  it('reopens the drawer and applies filters from the URL', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt(`/sessions/s1/recommendations?impact=High&view=findings&open=${encodeURIComponent(`st-001|${rid}`)}`)
    expect(await screen.findByRole('region', { name: 'Recommendation detail' })).toBeInTheDocument()
    expect(calls.some((u) => u.includes('/recommendations?') && u.includes('impact=High'))).toBe(true)
    await userEvent.click(screen.getByRole('button', { name: 'Close detail' }))
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?impact=High&view=findings'))
  })

  it('keeps the drawer closed when the open row is not on the page', async () => {
    mockApi([])
    renderAt('/sessions/s1/recommendations?view=findings&open=missing%7Cx')
    expect(await screen.findByRole('table', { name: 'Recommendations' })).toBeInTheDocument()
    expect(screen.queryByRole('region', { name: 'Recommendation detail' })).not.toBeInTheDocument()
  })

  it('shows subscription names and filters by subscription ID', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/sessions/s1/recommendations?view=findings')
    await userEvent.click(await screen.findByRole('combobox', { name: 'Subscription' }))
    await userEvent.click(await screen.findByRole('option', { name: 'Production' }))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(calls.some((u) => u.includes('/recommendations?') && u.includes('subscriptionId=sub-1'))).toBe(true))
    expect(screen.getByRole('combobox', { name: 'Subscription' })).toHaveTextContent('Production')
    expect(screen.getByTestId('search').textContent).toBe('?view=findings&subscriptionId=sub-1')
  })

  it('removes only the recommendation filter when its chip is deleted', async () => {
    mockApi([])
    renderAt('/sessions/s1/recommendations?view=findings&recommendationId=st-001&impact=High&page=2')
    const chip = await screen.findByRole('button', { name: 'Recommendation: st-001' })
    await userEvent.click(chip.querySelector('svg')!)
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?view=findings&impact=High'))
  })

  it('sends two selected impacts as repeated params and shows facet counts', async () => {
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        calls.push(url)
        const body = url.includes('/filters')
          ? {
              impacts: ['High', 'Medium', 'Low'],
              facets: {
                recommendations: { impact: [{ key: 'High', count: 3 }, { key: 'Low', count: 1 }], category: [], source: [], resourceType: [], subscriptionId: [], resourceGroup: [] },
                resources: { type: [], subscriptionId: [], resourceGroup: [], location: [] },
              },
            }
          : { items: [row], total: 1, limit: 50, offset: 0 }
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
      }),
    )
    renderAt('/sessions/s1/recommendations?view=findings&page=1')
    await userEvent.click(await screen.findByRole('combobox', { name: 'Impact' }))
    expect(await screen.findByRole('option', { name: 'Medium (0)' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('option', { name: 'High (3)' }))
    await userEvent.click(screen.getByRole('option', { name: 'Low (1)' }))
    await userEvent.keyboard('{Escape}')
    await waitFor(() => expect(calls.some((u) => u.includes('/recommendations?') && u.includes('impact=High&impact=Low'))).toBe(true))
    expect(screen.getByTestId('search').textContent).toBe('?view=findings&impact=High&impact=Low')
    expect(screen.getByRole('combobox', { name: 'Impact' })).toHaveTextContent('High, Low')

    await userEvent.click(screen.getByRole('button', { name: 'Clear all' }))
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?view=findings'))
    expect(screen.getByRole('searchbox', { name: 'Search' })).toHaveFocus()
  })

  it('toggles to grouped mode and drills into a recommendation', async () => {
    const calls: string[] = []
    const group = { recommendationId: 'st-001', recommendation: 'Enable soft delete', impact: 'High', category: 'Reliability', resourceType: 'Microsoft.Storage/storageAccounts', source: 'azqr', impactedResources: 4 }
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        calls.push(url)
        const body = url.includes('/filters') ? {} : url.includes('/recommendations/grouped') ? { items: [group], total: 1, limit: 50, offset: 0 } : { items: [row], total: 1, limit: 50, offset: 0 }
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
      }),
    )
    renderAt('/sessions/s1/recommendations?impact=High&view=findings&page=2')
    expect(await screen.findByRole('group', { name: 'Group recommendations' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'By recommendation' }))
    expect(await screen.findByRole('table', { name: 'Recommendations by recommendation' })).toBeInTheDocument()
    expect(screen.getByTestId('search').textContent).toBe('?impact=High')
    expect(screen.getByRole('button', { name: 'By recommendation' })).toHaveAttribute('aria-pressed', 'true')
    await waitFor(() => expect(calls.some((u) => u.includes('/recommendations/grouped?') && u.includes('impact=High'))).toBe(true))
    expect(screen.getByRole('cell', { name: '4' })).toBeInTheDocument()

    const groupRow = screen.getByRole('row', { name: 'Show impacted resources: Enable soft delete, 4' })
    groupRow.focus()
    await userEvent.keyboard('{Enter}')
    expect(await screen.findByRole('table', { name: 'Recommendations' })).toBeInTheDocument()
    expect(screen.getByTestId('search').textContent).toBe('?impact=High&recommendationId=st-001&view=findings')
    await waitFor(() => expect(calls.some((u) => /\/recommendations\?.*recommendationId=st-001/.test(u))).toBe(true))
  })
})
