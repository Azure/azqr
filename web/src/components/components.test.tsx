import { useRef, useState } from 'react'
import { describe, expect, it, vi } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import type { ColumnDef } from '@tanstack/react-table'
import { ThemeProvider } from '@mui/material'
import { buildTheme } from '../theme/theme'
import { DataTable, initialTableState } from './DataTable'
import { ErrorBoundary } from './ErrorBoundary'
import { MemoryRouter } from 'react-router-dom'
import { NotFound } from '../views/NotFound'
import { ImpactChip } from './common'
import { buildScanRequest } from '../views/ScanView'
import { query } from '../api/client'
import { FilterChips, type ActiveFilter } from './FilterChips'
import { TrendChart } from './TrendChart'
import type { TrendPoint } from '../api/client'

interface Row {
  name: string
}
const columns: ColumnDef<Row>[] = [{ id: 'name', header: 'Name', cell: ({ row }) => row.original.name }]

describe('DataTable', () => {
  it('cycles server-side sort ascending, descending, none and exposes aria-sort', async () => {
    const calls: string[] = []
    const Harness = ({ sorting }: { sorting: { id: string; desc: boolean }[] }) => (
      <DataTable
        label="Things"
        columns={columns}
        rows={[{ name: 'a' }]}
        total={1}
        state={{ ...initialTableState, sorting }}
        onChange={(s) => calls.push(JSON.stringify(s.sorting))}
      />
    )
    const { rerender } = render(<Harness sorting={[]} />)
    await userEvent.click(screen.getByRole('button', { name: 'Name' }))
    rerender(<Harness sorting={[{ id: 'name', desc: false }]} />)
    expect(screen.getByRole('columnheader', { name: 'Name' })).toHaveAttribute('aria-sort', 'ascending')
    await userEvent.click(screen.getByRole('button', { name: 'Name' }))
    rerender(<Harness sorting={[{ id: 'name', desc: true }]} />)
    await userEvent.click(screen.getByRole('button', { name: 'Name' }))
    expect(calls).toEqual(['[{"id":"name","desc":false}]', '[{"id":"name","desc":true}]', '[]'])
  })
})

describe('DataTable keyboard and announcements', () => {
  const linkColumns: ColumnDef<Row>[] = [
    {
      id: 'name',
      header: 'Name',
      cell: ({ row }) => (
        <a href="#x" onClick={(e) => e.preventDefault()}>
          {row.original.name}
        </a>
      ),
    },
  ]

  it('activates a clickable row with Enter but leaves nested links alone', async () => {
    const onRowClick = vi.fn()
    render(
      <DataTable label="Things" columns={linkColumns} rows={[{ name: 'a' }]} total={1} state={initialTableState} onChange={() => {}} onRowClick={onRowClick} rowLabel={(r) => r.name} />,
    )
    await userEvent.tab() // sort header
    await userEvent.tab()
    const row = screen.getByRole('row', { name: 'a' })
    expect(row).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(onRowClick).toHaveBeenCalledTimes(1)
    await userEvent.tab()
    expect(screen.getByRole('link', { name: 'a' })).toHaveFocus()
    await userEvent.keyboard('{Enter}')
    expect(onRowClick).toHaveBeenCalledTimes(1)
  })

  it('announces the result count once loading settles', () => {
    const props = { label: 'Things', columns, state: initialTableState, onChange: () => {} }
    const { rerender } = render(<DataTable {...props} rows={[{ name: 'a' }]} total={1} />)
    expect(screen.getByRole('status')).toHaveTextContent('1 result')
    rerender(<DataTable {...props} rows={[{ name: 'a' }]} total={7} loading />)
    expect(screen.getByRole('status')).toHaveTextContent('1 result')
    rerender(<DataTable {...props} rows={[{ name: 'a' }]} total={7} />)
    expect(screen.getByRole('status')).toHaveTextContent('7 results')
  })

  it('sets a per-route document title', () => {
    render(
      <MemoryRouter>
        <NotFound />
      </MemoryRouter>,
    )
    expect(document.title).toBe('Page not found · azqr')
  })
})

describe('ImpactChip', () => {
  it('shows the impact as text, not colour alone', () => {
    render(
      <ThemeProvider theme={buildTheme('dark')}>
        <ImpactChip impact="High" />
      </ThemeProvider>,
    )
    expect(screen.getByText('High')).toBeInTheDocument()
  })
})

describe('buildScanRequest', () => {
  const base = {
    subscriptions: [],
    name: '',
    managementGroups: [],
    resourceGroups: [],
    services: [],
    stageParams: [],
    plugins: [],
    pluginOnly: false,
    pluginOptions: {},
    stages: { advisor: true, defender: true, diagnostics: true, 'defender-recommendations': false, arc: false, policy: false, cost: false },
    mask: true,
    xlsx: false,
    json: false,
    csv: false,
  }

  it('sends only what differs from the defaults', () => {
    expect(buildScanRequest(base)).toEqual({ mask: true })
  })

  it('sends a trimmed session name only when given', () => {
    expect(buildScanRequest({ ...base, name: '  Weekly prod ' })).toEqual({ mask: true, name: 'Weekly prod' })
  })

  it('enables extra stages and disables cleared defaults', () => {
    const req = buildScanRequest({ ...base, subscriptions: ['s1'], stages: { ...base.stages, cost: true, defender: false } })
    expect(req).toEqual({ mask: true, subscriptions: ['s1'], stages: ['-defender', 'cost'] })
  })

  const catalog = [
    { name: 'region-selection', description: 'd', type: 'internal', options: [{ key: 'target-regions', description: 'regions' }] },
    { name: 'sql-eol', description: 'd', type: 'internal', options: [] },
  ]

  it('sends plugin options only for selected plugins that declare them', () => {
    const f = { ...base, plugins: ['sql-eol'], pluginOptions: { 'target-regions': 'eastus' } }
    expect(buildScanRequest(f, catalog)).toEqual({ mask: true, plugins: ['sql-eol'] })
    expect(buildScanRequest({ ...f, plugins: ['region-selection'], pluginOptions: { 'target-regions': ' eastus,westus ' } }, catalog)).toEqual({
      mask: true,
      plugins: ['region-selection'],
      stageParams: ['plugin.target-regions=eastus,westus'],
    })
  })

  it('ignores stages and services in a plugin-only run', () => {
    const f = { ...base, pluginOnly: true, plugins: ['sql-eol'], services: ['aks'], stages: { ...base.stages, cost: true } }
    expect(buildScanRequest(f, catalog)).toEqual({ mask: true, plugins: ['sql-eol'], pluginOnly: true })
  })
})

describe('query', () => {
  it('drops empty values and encodes the rest', () => {
    expect(query({ a: '', b: 'x y', c: undefined, d: 0, e: false, f: true, g: ['1', '', '2'], h: [] })).toBe('?b=x+y&d=0&f=true&g=1&g=2')
  })
})

describe('ErrorBoundary', () => {
  it('shows a fallback for a render error and recovers on reset or key change', async () => {
    let fail = true
    const Child = () => {
      if (fail) throw new Error('boom')
      return <p>content</p>
    }
    const spy = vi.spyOn(console, 'error').mockImplementation(() => {})
    const { rerender } = render(
      <ErrorBoundary resetKey="/a">
        <Child />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toHaveTextContent('boom')
    rerender(
      <ErrorBoundary resetKey="/a">
        <Child />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toBeInTheDocument()
    fail = false
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(screen.getByText('content')).toBeInTheDocument()

    fail = true
    rerender(
      <ErrorBoundary resetKey="/b">
        <Child key="x" />
      </ErrorBoundary>,
    )
    expect(screen.getByRole('alert')).toBeInTheDocument()
    fail = false
    rerender(
      <ErrorBoundary resetKey="/c">
        <Child key="x" />
      </ErrorBoundary>,
    )
    expect(screen.getByText('content')).toBeInTheDocument()
    spy.mockRestore()
  })
})

describe('FilterChips', () => {
  const filters: ActiveFilter[] = [
    { key: 'impact', label: 'Impact', value: 'High' },
    { key: 'impact', label: 'Impact', value: 'Low' },
    { key: 'subscriptionId', label: 'Subscription', value: 'sub-1', valueLabel: 'Production' },
  ]

  it('renders nothing without active filters', () => {
    const { container } = render(<FilterChips filters={[]} onRemove={() => {}} onClearAll={() => {}} />)
    expect(container).toBeEmptyDOMElement()
  })

  it('removes one value with the keyboard and moves focus to the next chip', async () => {
    const removed: ActiveFilter[] = []
    const Harness = () => {
      const [list, setList] = useState(filters)
      return (
        <FilterChips
          filters={list}
          onRemove={(f) => {
            removed.push(f)
            setList((cur) => cur.filter((x) => x !== f))
          }}
          onClearAll={() => setList([])}
        />
      )
    }
    render(<Harness />)
    expect(screen.getByRole('group', { name: 'Active filters' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Subscription: Production' })).toBeInTheDocument()
    screen.getByRole('button', { name: 'Impact: High' }).focus()
    await userEvent.keyboard('{Delete}')
    expect(removed).toEqual([filters[0]])
    expect(screen.queryByRole('button', { name: 'Impact: High' })).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Impact: Low' })).toHaveFocus()
  })

  it('clears all filters and focuses the fallback element', async () => {
    const Harness = () => {
      const [list, setList] = useState(filters)
      const ref = useRef<HTMLInputElement>(null)
      return (
        <>
          <input aria-label="Search" ref={ref} />
          <FilterChips filters={list} onRemove={() => {}} onClearAll={() => setList([])} fallbackFocus={ref} />
        </>
      )
    }
    render(<Harness />)
    await userEvent.click(screen.getByRole('button', { name: 'Clear all' }))
    expect(screen.queryByRole('group', { name: 'Active filters' })).not.toBeInTheDocument()
    expect(screen.getByRole('textbox', { name: 'Search' })).toHaveFocus()
  })
})

describe('TrendChart', () => {
  const point = (sessionId: string, startedAt: string, high: number, medium: number, low: number) =>
    ({ sessionId, startedAt, status: 'completed', counts: {}, byImpact: { High: high, Medium: medium, Low: low } }) as unknown as TrendPoint
  const points = [point('s1', '2026-01-01T10:00:00Z', 3, 2, 1), point('s2', '2026-01-02T10:00:00Z', 1, 0, 4)]

  it('exposes one focusable point per session labelled with every series value', async () => {
    render(
      <MemoryRouter>
        <TrendChart points={points} mode="impact" />
      </MemoryRouter>,
    )
    expect(screen.getByRole('group', { name: /Latest: High 1, Medium 0, Low 4\./ })).toBeInTheDocument()
    const marks = screen.getAllByRole('img', { name: /High \d+, Medium \d+, Low \d+$/ })
    expect(marks).toHaveLength(2)
    expect(marks[0]).toHaveAccessibleName(expect.stringMatching(/: High 3, Medium 2, Low 1$/))
    await userEvent.tab()
    expect(marks[0]).toHaveFocus()
    await userEvent.tab()
    expect(marks[1]).toHaveFocus()
  })

  it('toggles a data table with a link per session', async () => {
    render(
      <MemoryRouter>
        <TrendChart points={points} mode="impact" />
      </MemoryRouter>,
    )
    const toggle = screen.getByRole('button', { name: 'Show as table' })
    expect(toggle).toHaveAttribute('aria-expanded', 'false')
    expect(screen.queryByRole('table', { name: 'Trend data' })).not.toBeInTheDocument()
    await userEvent.click(toggle)
    expect(screen.getByRole('button', { name: 'Hide table' })).toHaveAttribute('aria-expanded', 'true')
    const table = screen.getByRole('table', { name: 'Trend data' })
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Date', 'Session', 'High', 'Medium', 'Low'])
    expect(within(table).getByRole('link', { name: 's1' })).toHaveAttribute('href', '/sessions/s1')
    expect(within(table).getAllByRole('row')[2]).toHaveTextContent(/s2104$/)
    await userEvent.click(screen.getByRole('button', { name: 'Hide table' }))
    expect(screen.queryByRole('table', { name: 'Trend data' })).not.toBeInTheDocument()
  })
})
