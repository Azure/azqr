import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom'
import { CompareView } from './CompareView'

const vm = (n: string) => `/subscriptions/sub-1/resourceGroups/rg/providers/Microsoft.Compute/virtualMachines/${n}`

const findings = {
  sourceSessionId: 'old',
  targetSessionId: 'new',
  summary: { new: 1, resolved: 1, unchanged: 0 },
  items: [
    { change: 'new', recommendationId: 'vm-1', recommendation: 'Use zones', impact: 'High', category: 'Reliability', resourceType: 'Microsoft.Compute/virtualMachines', resourceId: vm('vm1'), name: 'vm1' },
    { change: 'resolved', recommendationId: 'vm-2', recommendation: 'Use managed disks', impact: 'Low', category: 'Reliability', resourceType: 'Microsoft.Compute/virtualMachines', resourceId: vm('vm2'), name: 'vm2' },
  ],
  total: 2,
  limit: 50,
  offset: 0,
}

function mockApi(calls: string[]) {
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      calls.push(url)
      const body = url.includes('/compare/findings')
        ? findings
        : url.includes('/compare')
          ? { summary: {}, recommendationChanges: [], resourceChanges: [], recommendationTotal: 0, resourceTotal: 0 }
          : { items: [], total: 0, limit: 200, offset: 0 }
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
            path="compare"
            element={
              <>
                <CompareView />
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

describe('CompareView findings', () => {
  it('opens the findings tab with summary cards, text chips and session-aware links', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/compare?source=old&target=new')
    await userEvent.click(await screen.findByRole('button', { name: 'Findings' }))
    expect(screen.getByTestId('search').textContent).toBe('?source=old&target=new&section=findings')
    const table = await screen.findByRole('table', { name: 'Finding changes' })
    expect(screen.getByText('New findings')).toBeInTheDocument()
    expect(screen.getByText('Resolved findings')).toBeInTheDocument()
    expect(screen.getByText('Unchanged findings')).toBeInTheDocument()
    expect(within(table).getByText('New')).toBeInTheDocument()
    expect(within(table).getByText('Resolved')).toBeInTheDocument()
    expect(within(table).getByRole('link', { name: 'vm1' })).toHaveAttribute('href', `/sessions/new/resources/detail?resourceId=${encodeURIComponent(vm('vm1'))}`)
    expect(within(table).getByRole('link', { name: 'vm2' })).toHaveAttribute('href', `/sessions/old/resources/detail?resourceId=${encodeURIComponent(vm('vm2'))}`)
    expect(calls.some((u) => u.includes('/compare/findings?') && u.includes('source=old') && u.includes('target=new'))).toBe(true)
  })

  it('names the session pickers by their labels', async () => {
    mockApi([])
    renderAt('/compare?source=old&target=new')
    expect(await screen.findByRole('combobox', { name: 'Source (older)' })).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Target (newer)' })).toBeInTheDocument()
  })

  it('sends the change filter and keeps it in the URL', async () => {
    const calls: string[] = []
    mockApi(calls)
    renderAt('/compare?source=old&target=new&section=findings&f.page=1')
    await screen.findByRole('table', { name: 'Finding changes' })
    await userEvent.click(screen.getByRole('combobox', { name: 'Finding change' }))
    await userEvent.click(await screen.findByRole('option', { name: 'Resolved' }))
    expect(screen.getByTestId('search').textContent).toBe('?source=old&target=new&section=findings&f.change=resolved')
    await waitFor(() => expect(calls.some((u) => u.includes('/compare/findings?') && u.includes('change=resolved') && u.includes('offset=0'))).toBe(true))
  })
})
