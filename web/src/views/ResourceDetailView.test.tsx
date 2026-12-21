import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { ResourceDetailView } from './ResourceDetailView'

const resourceId = '/subscriptions/sub-1/resourceGroups/rg1/providers/Microsoft.Compute/virtualMachines/vm1'

const detail = {
  resource: { id: resourceId, subscriptionId: 'sub-1', resourceGroup: 'rg1', type: 'microsoft.compute/virtualmachines', location: 'westeurope', name: 'vm1' },
  recommendations: [
    {
      recommendationId: 'r1',
      resourceType: 'microsoft.compute/virtualmachines',
      recommendation: 'Use availability zones',
      resourceId,
      subscriptionId: 'sub-1',
      resourceGroup: 'rg1',
      name: 'vm1',
      category: 'HighAvailability',
      impact: 'High',
      source: 'APRL',
    },
  ],
  advisor: [
    { recommendationId: 'a1', resourceId, subscriptionId: 'sub-1', type: 'vm', name: 'vm1', category: 'Cost', impact: 'Low', description: 'Right-size the VM' },
    { recommendationId: 'a2', resourceId, subscriptionId: 'sub-1', type: 'vm', name: 'vm1', category: 'Security', impact: 'High', description: 'Patch the VM' },
  ],
  defender: [],
  policy: [{ resourceId, subscriptionId: 'sub-1', policyDisplayName: 'Require tags', complianceState: 'NonCompliant' }],
}

afterEach(() => vi.unstubAllGlobals())

function renderView(fetchMock: (url: string) => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn(fetchMock))
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={[`/sessions/s1/resource?resourceId=${encodeURIComponent(resourceId)}`]}>
        <Routes>
          <Route path="sessions/:id/resource" element={<ResourceDetailView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

describe('ResourceDetailView', () => {
  it('renders every source section with counts from one request and opens the drawer', async () => {
    const fetchMock = vi.fn<(url: string) => Promise<Response>>(() => Promise.resolve(new Response(JSON.stringify(detail), { status: 200 })))
    renderView(fetchMock)

    expect(await screen.findByRole('heading', { name: 'Recommendations (1)' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Advisor (2)' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Defender (0)' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Policy (1)' })).toBeInTheDocument()
    expect(within(screen.getByRole('table', { name: 'Advisor for this resource' })).getByText('Patch the VM')).toBeInTheDocument()
    expect(within(screen.getByRole('table', { name: 'Defender for this resource' })).getByText('No Defender recommendations for this resource.')).toBeInTheDocument()
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(fetchMock.mock.calls[0][0]).toContain(`/sessions/s1/resource?resourceId=${encodeURIComponent(resourceId)}`)

    await userEvent.click(screen.getByRole('button', { name: 'Use availability zones' }))
    expect(await screen.findByRole('region', { name: 'Recommendation detail' })).toBeInTheDocument()
  })

  it('shows the error state when the resource is not found', async () => {
    renderView(() => Promise.resolve(new Response(JSON.stringify({ error: { code: 'not_found', message: 'resource not found' } }), { status: 404 })))
    expect(await screen.findByRole('alert')).toHaveTextContent('resource not found')
  })
})
