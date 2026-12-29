import { afterEach, describe, expect, it, vi } from 'vitest'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { MemoryRouter } from 'react-router-dom'
import { ScanView } from './ScanView'

const plugin = (name: string, options: { key: string; description: string }[] = []) => ({ name, description: `${name} desc`, type: 'internal', options })

afterEach(() => vi.unstubAllGlobals())

describe('ScanView plugin picker', () => {
  it('selects a single plugin in plugin-only mode', async () => {
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      const body = url.endsWith('/plugins') ? { items: [plugin('ai-gov'), plugin('region-selection', [{ key: 'target-regions', description: 'r' }]), plugin('zone-mapping')] } : url.endsWith('/scans') ? [] : { subscriptions: [], managementGroups: [] }
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))
    }))
    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <MemoryRouter><ScanView /></MemoryRouter>
      </QueryClientProvider>,
    )
    await userEvent.click(await screen.findByRole('tab', { name: 'Plugins' }))
    for (const n of ['region-selection', 'ai-gov']) await userEvent.click(await screen.findByRole('checkbox', { name: new RegExp(n) }))
    await userEvent.click(await screen.findByRole('radio', { name: 'Only the selected plugin' }))
    // Plugin-only mode keeps a single selection, shown as radio options.
    expect(screen.queryByRole('checkbox', { name: /ai-gov/ })).toBeNull()
    expect(screen.getByRole('radio', { name: /region-selection/ })).toBeChecked()
    await userEvent.click(screen.getByRole('radio', { name: /zone-mapping/ }))
    expect(screen.getByRole('radio', { name: /zone-mapping/ })).toBeChecked()
    expect(screen.getByRole('radio', { name: /region-selection/ })).not.toBeChecked()
  }, 30000)
})
