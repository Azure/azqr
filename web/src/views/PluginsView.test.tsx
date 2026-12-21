import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { PluginsView } from './PluginsView'

function mock(runs: unknown) {
  vi.stubGlobal(
    'fetch',
    vi.fn((url: string) => {
      const body = url.includes('/sheets/')
        ? { plugin: 'demo', sheet: 'Findings', columns: ['Region', 'Status', 'Docs'], rows: [['eastus', 'OK', 'https://example.com/a'], ['westus', 'Failed', 'n/a']] }
        : runs
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    }),
  )
}

function renderView() {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={qc}>
      <MemoryRouter initialEntries={['/sessions/s1/plugins']}>
        <Routes>
          <Route path="sessions/:id/plugins" element={<PluginsView />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  )
}

afterEach(() => vi.unstubAllGlobals())

describe('PluginsView', () => {
  it('shows partial reasons, links URLs and filters rows', async () => {
    mock({ items: [{ name: 'demo', description: 'Demo plugin', partial: true, partialReasons: ['quota API denied'], sheets: [{ name: 'Findings', rows: 2 }] }] })
    renderView()
    expect(await screen.findByRole('alert')).toHaveTextContent('Partial results')
    expect(screen.getByText('quota API denied')).toBeInTheDocument()
    expect(await screen.findByRole('link', { name: 'https://example.com/a' })).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getByText('2 rows')).toBeInTheDocument()

    await userEvent.type(screen.getByLabelText('Search all columns'), 'west')
    await waitFor(() => expect(screen.getByText('1 of 2 rows')).toBeInTheDocument())
    expect(screen.queryByText('eastus')).not.toBeInTheDocument()
  })

  it('explains when no plugin ran', async () => {
    mock({ items: [] })
    renderView()
    expect(await screen.findByText('No plugin ran in this session.')).toBeInTheDocument()
  })
})
