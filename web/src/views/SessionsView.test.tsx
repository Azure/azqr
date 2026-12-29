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

function Search() {
  return <output data-testid="search">{useLocation().search}</output>
}

afterEach(() => vi.unstubAllGlobals())

describe('SessionsView', () => {
  it('sorts server-side and narrows by a date range held in the URL', async () => {
    const calls: string[] = []
    vi.stubGlobal(
      'fetch',
      vi.fn((url: string) => {
        calls.push(url)
        const body = { items: [session], total: 1, limit: 25, offset: 0 }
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
