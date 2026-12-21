import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { AdvisorView, ArcSqlView, CostsView, DefenderView, PolicyView, formatMoney } from './SourceViews'

const opts = {
  subscriptions: [{ id: 'sub-1', name: 'Production' }],
  advisorCategories: [],
  advisorImpacts: [],
  advisorTypes: [],
  defenderTiers: [],
  defenderSeverities: [],
  defenderCategories: [],
  defenderResourceTypes: [],
  policyStates: ['NonCompliant'],
  policyNames: [],
  policyTypes: [],
  arcStatuses: [],
  arcEditions: [],
  costServices: ['Storage'],
}

function mockApi(calls: string[]) {
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      calls.push(url)
      let body: unknown = { items: [], total: 0, limit: 50, offset: 0 }
      if (url.includes('/source-filters')) body = opts
      else if (url.includes('/policy'))
        body = {
          items: [
            { resourceId: '/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.Storage/storageAccounts/st1', policyDisplayName: 'p1', complianceState: 'NonCompliant' },
            { resourceId: '/subscriptions/sub-1', policyDisplayName: 'p2', complianceState: 'NonCompliant' },
          ],
          total: 2,
          limit: 50,
          offset: 0,
        }
      else if (url.includes('/advisor'))
        body = { items: [{ recommendationId: 'r1', resourceId: '/subscriptions/sub-2', subscriptionId: 'sub-2', subscriptionName: 'Development' }], total: 1, limit: 50, offset: 0 }
      else if (url.includes('/costs/summary'))
        body = { currencies: [{ currency: 'USD', total: 15.5, bySubscription: [{ key: 'sub-1', total: 15.5 }], byService: [{ key: 'Storage', total: 15.5 }] }] }
      else if (url.includes('/costs'))
        body = { items: [{ subscriptionId: 'sub-1', serviceName: 'Storage', value: '15.5', currency: 'USD' }], total: 1, limit: 50, offset: 0 }
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    }),
  )
}

function renderAt(path: string, el: React.ReactNode) {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="sessions/:id/*" element={el} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => vi.unstubAllGlobals())

describe('source views', () => {
  it('shows cost totals and rows and sends server-side sort', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/sessions/s1/costs', <CostsView />)
    expect(await screen.findByText('Total (USD)')).toBeInTheDocument()
    expect(screen.getByRole('table', { name: 'Cost items' })).toBeInTheDocument()
    await userEvent.click(screen.getByRole('button', { name: 'Cost' }))
    await waitFor(() => expect(calls.some((u) => u.includes('/costs?') && u.includes('sortBy=value'))).toBe(true))
  })

  it('shows subscription names with the ID as a tooltip', async () => {
    mockApi([])
    renderAt('/sessions/s1/costs?subscriptionId=sub-1', <CostsView />)
    const table = await screen.findByRole('table', { name: 'Cost items' })
    expect(await within(table).findByText('Production')).toHaveAttribute('title', 'sub-1')
    expect(within(screen.getByRole('table', { name: 'By subscription' })).getByText('Production')).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Subscription' })).toHaveTextContent('Production')
  })

  it('prefers the subscription name carried by the row', async () => {
    mockApi([])
    renderAt('/sessions/s1/advisor', <AdvisorView />)
    expect(await screen.findByText('Development')).toHaveAttribute('title', 'sub-2')
  })

  it('renders an empty source table without errors', async () => {
    mockApi([])
    renderAt('/sessions/s1/arc-sql', <ArcSqlView />)
    expect(await screen.findByText('Nothing to show.')).toBeInTheDocument()
  })

  it('links ARM resource IDs in a source table to resource detail', async () => {
    mockApi([])
    renderAt('/sessions/s1/policy', <PolicyView />)
    expect(await screen.findByRole('link', { name: 'st1' })).toHaveAttribute(
      'href',
      '/sessions/s1/resources/detail?resourceId=%2Fsubscriptions%2Fsub-1%2FresourceGroups%2Frg%2Fproviders%2FMicrosoft.Storage%2FstorageAccounts%2Fst1',
    )
    expect(screen.queryByRole('link', { name: 'sub-1' })).not.toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'State' })).toBeInTheDocument()
  })

  it('keeps the two Defender lists in separate URL params', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/sessions/s1/defender?rec.severity=High&plans.page=1', <DefenderView />)
    await waitFor(() => expect(calls.some((u) => u.includes('/defender/recommendations?'))).toBe(true))
    const rec = calls.find((u) => u.includes('/defender/recommendations?'))!
    const plans = calls.find((u) => u.includes('/defender/plans?'))!
    expect(rec).toContain('severity=High')
    expect(rec).toContain('offset=0')
    expect(plans).not.toContain('severity')
    expect(plans).toContain('offset=50')
  })

  it('reads cost filters from the URL for both the summary and the list', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/sessions/s1/costs?service=Storage', <CostsView />)
    await waitFor(() => expect(calls.some((u) => u.includes('/costs/summary?') && u.includes('service=Storage'))).toBe(true))
    expect(calls.some((u) => u.includes('/costs?') && u.includes('service=Storage'))).toBe(true)
  })

  it('falls back for an invalid currency code', () => {
    expect(formatMoney(1.5, 'XX?')).toBe('1.50 XX?')
  })
})
