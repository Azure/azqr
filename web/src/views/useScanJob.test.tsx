import { afterEach, describe, expect, it, vi } from 'vitest'
import { act, renderHook, waitFor } from '@testing-library/react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { useScanJob } from './useScanJob'

class FakeEventSource {
  static instances: FakeEventSource[] = []
  listeners: Record<string, (ev: MessageEvent<string>) => void> = {}
  constructor(public url: string) {
    FakeEventSource.instances.push(this)
  }
  addEventListener(type: string, fn: (ev: MessageEvent<string>) => void) {
    this.listeners[type] = fn
  }
  readyState = 0
  static CLOSED = 2
  onerror: (() => void) | null = null
  close() {}
}

afterEach(() => {
  vi.unstubAllGlobals()
  FakeEventSource.instances = []
})

describe('useScanJob', () => {
  it('does not carry the event cursor over to the next scan', async () => {
    vi.stubGlobal('EventSource', FakeEventSource)
    vi.stubGlobal('fetch', vi.fn((url: string) => {
      const id = url.split('/').pop()
      return Promise.resolve(new Response(JSON.stringify({ id, status: 'running' }), { status: 200 }))
    }))
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
    )
    const { rerender } = renderHook(({ id }) => useScanJob(id), { wrapper, initialProps: { id: 'job-1' } })
    await waitFor(() => expect(FakeEventSource.instances).toHaveLength(1))
    expect(FakeEventSource.instances[0].url).not.toContain('lastEventId')

    act(() => {
      FakeEventSource.instances[0].listeners.stage({ data: JSON.stringify({ seq: 7, type: 'stage', job: { id: 'job-1', status: 'running' } }) } as MessageEvent<string>)
    })
    rerender({ id: 'job-2' })
    await waitFor(() => expect(FakeEventSource.instances).toHaveLength(2))
    expect(FakeEventSource.instances[1].url).toContain('job-2')
    expect(FakeEventSource.instances[1].url).not.toContain('lastEventId')
  })

  it('refetches the job when the event stream fails so the error reaches the caller', async () => {
    vi.stubGlobal('EventSource', FakeEventSource)
    let calls = 0
    vi.stubGlobal('fetch', vi.fn(() => {
      calls++
      return Promise.resolve(calls === 1
        ? new Response(JSON.stringify({ id: 'job-1', status: 'running' }), { status: 200 })
        : new Response(JSON.stringify({ error: { code: 'not_found', message: 'scan not found' } }), { status: 404 }))
    }))
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>{children}</QueryClientProvider>
    )
    const { result } = renderHook(() => useScanJob('job-1'), { wrapper })
    await waitFor(() => expect(FakeEventSource.instances).toHaveLength(1))

    act(() => {
      const es = FakeEventSource.instances[0]
      es.readyState = FakeEventSource.CLOSED
      es.onerror?.()
    })
    await waitFor(() => expect(result.current.error).toBeTruthy())
  })
})
