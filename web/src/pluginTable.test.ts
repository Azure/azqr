import { describe, expect, it } from 'vitest'
import { columnFilters, distinctValues, filterRows, isHttpUrl, readableHeader, safeCsvValue, sortRows, statusTone, toCsv } from './pluginTable'

describe('pluginTable', () => {
  it('makes headers readable', () => {
    expect(readableHeader('ResourceID')).toBe('Resource ID')
    expect(readableHeader('target_region')).toBe('Target region')
    expect(readableHeader('subscriptionId')).toBe('Subscription Id')
  })

  it('only links http and https URLs', () => {
    expect(isHttpUrl('https://learn.microsoft.com/x')).toBe(true)
    expect(isHttpUrl('javascript:alert(1)')).toBe(false)
    expect(isHttpUrl('ftp://host')).toBe(false)
    expect(isHttpUrl('see https://x.y')).toBe(false)
  })

  it('badges short status values only', () => {
    expect(statusTone('OK')).toBe('success')
    expect(statusTone('No data')).toBe('warning')
    expect(statusTone('an unrelated sentence about ok')).toBeUndefined()
  })

  it('offers a dropdown only for few distinct values', () => {
    expect(distinctValues([['a'], ['b'], ['a']], 0)).toEqual(['a', 'b'])
    expect(distinctValues(Array.from({ length: 20 }, (_, i) => [String(i)]), 0)).toBeUndefined()
  })

  it('honours declared column filters and guesses only undeclared ones', () => {
    const rows = [['a', '1', 'x', 'p'], ['b', '2', 'y', 'q'], ['a', '3', 'z', 'r']]
    const f = columnFilters(rows, ['dropdown', 'none', 'search', ''])
    expect(f.get(0)).toEqual({ kind: 'dropdown', options: ['a', 'b'] })
    expect(f.has(1)).toBe(false)
    expect(f.get(2)).toEqual({ kind: 'search' })
    expect(f.get(3)).toEqual({ kind: 'dropdown', options: ['p', 'q', 'r'] })
  })

  it('filters by search, dropdown (exact) and text (contains)', () => {
    const rows = [['eastus', 'ok'], ['westus', 'error'], ['eastus2', 'ok']]
    expect(filterRows(rows, 'west', {}, new Set())).toHaveLength(1)
    expect(filterRows(rows, '', { 0: 'eastus' }, new Set([0]))).toHaveLength(1)
    expect(filterRows(rows, '', { 0: 'EAST' }, new Set())).toHaveLength(2)
  })

  it('sorts numbers numerically and text naturally without mutating', () => {
    const rows = [['10'], ['9'], ['100']]
    expect(sortRows(rows, { col: 0, desc: false }).map((r) => r[0])).toEqual(['9', '10', '100'])
    expect(sortRows(rows, { col: 0, desc: true }).map((r) => r[0])).toEqual(['100', '10', '9'])
    expect(rows[0][0]).toBe('10')
    expect(sortRows([['b2'], ['b10'], ['a']], { col: 0, desc: false }).map((r) => r[0])).toEqual(['a', 'b2', 'b10'])
  })

  it('quotes CSV cells', () => {
    expect(toCsv(['a', 'b'], [['x,y', 'say "hi"']])).toBe('a,b\r\n"x,y","say ""hi"""\r\n')
  })

  it.each([
    ['=1+2', "'=1+2"],
    ['@SUM(A1)', "'@SUM(A1)"],
    ['-5', '-5'],
    ['+1.5', '+1.5'],
    ["-cmd|' /C", "'-cmd|' /C"],
    ['-Inf', "'-Inf"],
    ['1e5', '1e5'],
    ['\tx', "'\tx"],
    ['', ''],
  ])('neutralizes CSV formula cell %j', (input, want) => {
    expect(safeCsvValue(input)).toBe(want)
  })

  it('neutralizes before quoting', () => {
    expect(toCsv(['a'], [['=HYPERLINK("x")']])).toBe('a\r\n"\'=HYPERLINK(""x"")"\r\n')
  })
})
