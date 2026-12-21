import { afterEach, describe, expect, it, vi } from 'vitest'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, useLocation } from 'react-router-dom'
import { dayBound, SessionsView } from './SessionsView'

const counts = (total: number, high: number, medium: number, low: number) => ({
  resources: 10,
  impactedResources: total,
  impactedHigh: high,
  impactedMedium: medium,
  impactedLow: low,
})
const session = { id: 's2', kind: 'scan', status: 'completed', startedAt: '2026-01-02T00:00:00Z', scopeId: 'scope-1', params: {}, counts: counts(6, 3, 2, 1) }
const trend = [
  { sessionId: 's1', startedAt: '2026-01-01T00:00:00Z', status: 'completed', counts: counts(4, 2, 1, 1), byImpact: { High: 2, Medium: 1, Low: 1 } },
  { sessionId: 's2', startedAt: '2026-01-02T00:00:00Z', status: 'completed', counts: counts(6, 3, 2, 1), byImpact: { High: 3, Medium: 2, Low: 1 } },
]

function Search() {
  return <output data-testid="search">{useLocation().search}</output>
}

afterEach(() => vi.unstubAllGlobals())

describe('SessionsView', () => {
  it('switches the trend between total and per-impact series and keeps it in the URL', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        const body = url.includes('/trends') ? trend : { items: [session], total: 1, limit: 25, offset: 0 }
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
      }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/sessions']}>
          <SessionsView />
          <Search />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    expect(await screen.findByRole('group', { name: /Latest: Impacted resources 6\./ })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'By impact' }))
    expect(await screen.findByRole('group', { name: /Latest: High 3, Medium 2, Low 1\./ })).toBeInTheDocument()
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?trend=impact'))
  })

  it('sorts server-side and narrows by a date range held in the URL', async () => {
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        calls.push(url)
        const body = url.includes('/trends') ? trend : { items: [session], total: 1, limit: 25, offset: 0 }
        return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
      }),
    )
    const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={qc}>
        <MemoryRouter initialEntries={['/sessions?from=2026-01-02']}>
          <SessionsView />
          <Search />
        </MemoryRouter>
      </QueryClientProvider>,
    )
    const since = encodeURIComponent(dayBound('2026-01-02', false)!)
    await waitFor(() => expect(calls.some((u) => u.startsWith('/api/v1/sessions?') && u.includes(`since=${since}`))).toBe(true))
    expect(screen.getByLabelText('From')).toHaveValue('2026-01-02')

    await userEvent.click(await screen.findByRole('button', { name: 'Impacted' }))
    await waitFor(() => expect(calls.some((u) => u.includes('sortBy=impacted_resources') && u.includes(`since=${since}`))).toBe(true))
    expect(screen.getByTestId('search').textContent).toBe('?from=2026-01-02&sort=impacted_resources')
    expect(screen.queryByRole('button', { name: 'Scope' })).not.toBeInTheDocument()

    fireEvent.change(screen.getByLabelText('From'), { target: { value: '' } })
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?sort=impacted_resources'))
  })
})
