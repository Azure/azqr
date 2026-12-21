import { describe, expect, it } from 'vitest'
import { act, render, screen } from '@testing-library/react'
import { MemoryRouter, useLocation, useNavigationType } from 'react-router-dom'
import { tableFromUrl, tableToUrl, useUrlState, type SetOptions } from './useUrlState'

const defaults = { impact: '', page: 0, size: 50 }
let setter: (p: Partial<typeof defaults>, o?: SetOptions) => void = () => {}

function Probe({ prefix }: { prefix?: string }) {
  const [state, set] = useUrlState(defaults, prefix)
  setter = set
  const loc = useLocation()
  const nav = useNavigationType()
  return (
    <>
      <output data-testid="state">{JSON.stringify(state)}</output>
      <output data-testid="search">{loc.search}</output>
      <output data-testid="nav">{nav}</output>
    </>
  )
}

const renderAt = (url: string, prefix?: string) =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <Probe prefix={prefix} />
    </MemoryRouter>,
  )

describe('useUrlState', () => {
  it('reads values, falls back on invalid numbers and keeps foreign params', () => {
    renderAt('/x?impact=High&page=abc&size=100&keep=1')
    expect(JSON.parse(screen.getByTestId('state').textContent!)).toEqual({ impact: 'High', page: 0, size: 100 })
    act(() => setter({ impact: 'Low', page: 2 }))
    expect(screen.getByTestId('search').textContent).toBe('?impact=Low&page=2&size=100&keep=1')
  })

  it('omits defaults and applies a multi-key patch as one push', () => {
    renderAt('/x?impact=High&page=3')
    act(() => setter({ impact: '', page: 0 }))
    expect(screen.getByTestId('search').textContent).toBe('')
    expect(screen.getByTestId('nav').textContent).toBe('PUSH')
  })

  it('replaces the history entry when asked', () => {
    renderAt('/x')
    act(() => setter({ impact: 'a' }, { replace: true }))
    expect(screen.getByTestId('nav').textContent).toBe('REPLACE')
  })

  it('namespaces keys with a prefix', () => {
    renderAt('/x?a.impact=High&impact=Other', 'a.')
    expect(JSON.parse(screen.getByTestId('state').textContent!).impact).toBe('High')
    act(() => setter({ page: 1 }))
    expect(screen.getByTestId('search').textContent).toBe('?a.impact=High&impact=Other&a.page=1')
  })

  it('round-trips string arrays as repeated params', () => {
    let set: (p: Partial<{ type: string[]; page: number }>) => void = () => {}
    function ArrayProbe() {
      const [state, s] = useUrlState({ type: [] as string[], page: 0 })
      set = s
      return <output data-testid="arr">{JSON.stringify(state)}</output>
    }
    render(
      <MemoryRouter initialEntries={['/x?type=a&type=&type=b&keep=1']}>
        <ArrayProbe />
        <Probe />
      </MemoryRouter>,
    )
    expect(JSON.parse(screen.getByTestId('arr').textContent!)).toEqual({ type: ['a', 'b'], page: 0 })
    act(() => set({ type: ['c', 'd e'], page: 1 }))
    expect(screen.getByTestId('search').textContent).toBe('?keep=1&type=c&type=d+e&page=1')
    expect(JSON.parse(screen.getByTestId('arr').textContent!).type).toEqual(['c', 'd e'])
    act(() => set({ type: [] }))
    expect(screen.getByTestId('search').textContent).toBe('?keep=1&page=1')
  })

  it('round-trips table state', () => {
    const t = { page: 2, pageSize: 100, sorting: [{ id: 'name', desc: true }] }
    expect(tableToUrl(t)).toEqual({ page: 2, size: 100, sort: '-name' })
    expect(tableFromUrl(tableToUrl(t))).toEqual(t)
  })
})
