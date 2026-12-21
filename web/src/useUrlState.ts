import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'
import type { SortingState } from '@tanstack/react-table'
import { initialTableState, type ServerTableState } from './components/DataTable'

type Value = string | number | string[]
type Shape = Record<string, Value>

const sameValue = (a: Value | undefined, b: Value) =>
  Array.isArray(a) || Array.isArray(b) ? JSON.stringify(a) === JSON.stringify(b) : a === b

export interface SetOptions {
  // replace updates the current history entry instead of pushing one (e.g. while typing).
  replace?: boolean
}

// useUrlState keeps a flat record of view state in the query string. Keys are namespaced by
// prefix, values equal to their default are omitted, and params the hook does not own are kept.
// Numbers that fail to parse fall back to their default. Keys with an array default hold string
// lists, written as repeated params; an empty list removes the key.
export function useUrlState<S extends Shape>(defaults: S, prefix = ''): [S, (patch: Partial<S>, opts?: SetOptions) => void] {
  const [params, setParams] = useSearchParams()

  const state = useMemo(() => {
    const out: Shape = { ...defaults }
    for (const [k, d] of Object.entries(defaults)) {
      if (Array.isArray(d)) {
        const all = params.getAll(prefix + k).filter((v) => v !== '')
        if (all.length > 0) out[k] = all
        continue
      }
      const raw = params.get(prefix + k)
      if (raw === null) continue
      if (typeof d === 'number') {
        const n = Number(raw)
        out[k] = raw.trim() !== '' && Number.isFinite(n) ? n : d
      } else {
        out[k] = raw
      }
    }
    return out as S
    // defaults is treated as a constant per call site; serialise it so inline objects are stable.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [params, prefix, JSON.stringify(defaults)])

  const set = useCallback(
    (patch: Partial<S>, opts?: SetOptions) => {
      setParams(
        (cur) => {
          const next = new URLSearchParams(cur)
          for (const [k, v] of Object.entries(patch)) {
            if (Array.isArray(v)) {
              next.delete(prefix + k)
              for (const item of v) if (item !== '') next.append(prefix + k, item)
            } else if (v === undefined || sameValue(v, defaults[k]) || v === '') next.delete(prefix + k)
            else next.set(prefix + k, String(v))
          }
          return next
        },
        { replace: opts?.replace },
      )
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [setParams, prefix, JSON.stringify(defaults)],
  )

  return [state, set]
}

// Table paging and sorting as URL fields: page, size and sort ("field" or "-field").
export const tableDefaults = { page: 0, size: initialTableState.pageSize, sort: '' }

export function tableFromUrl(s: { page: number; size: number; sort: string }): ServerTableState {
  const sorting: SortingState = s.sort ? [{ id: s.sort.replace(/^-/, ''), desc: s.sort.startsWith('-') }] : []
  return { page: Math.max(0, s.page), pageSize: s.size > 0 ? s.size : initialTableState.pageSize, sorting }
}

export function tableToUrl(t: ServerTableState): { page: number; size: number; sort: string } {
  const s = t.sorting[0]
  return { page: t.page, size: t.pageSize, sort: s ? `${s.desc ? '-' : ''}${s.id}` : '' }
}
