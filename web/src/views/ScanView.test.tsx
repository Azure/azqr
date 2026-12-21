import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ScanView } from './ScanView'

const plugin = (name: string, options: { key: string; description: string }[] = []) => ({ name, description: `${name} desc`, type: 'internal', options })

afterEach(() => vi.unstubAllGlobals())

describe('ScanView plugin picker', () => {
  it('selects several plugins', async () => {
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      const body = url.endsWith('/plugins') ? { items: [plugin('ai-gov'), plugin('region-selection', [{ key: 'target-regions', description: 'r' }]), plugin('zone-mapping')] } : url.endsWith('/scans') ? [] : { subscriptions: [], managementGroups: [] }
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    }))
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter><ScanView /></MemoryRouter>
      </QueryClientProvider>,
    )
    await userEvent.click(await screen.findByRole('radio', { name: 'Only the selected plugins' }))
    for (const n of ['region-selection', 'ai-gov', 'zone-mapping']) await userEvent.click(await screen.findByRole('checkbox', { name: new RegExp(n) }))
    expect(screen.getAllByRole('checkbox', { checked: true })).toHaveLength(4)
  }, 30000)
})
