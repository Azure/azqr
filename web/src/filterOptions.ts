import type { ActiveFilter } from './components/FilterChips'

export type Option = string | { value: string; label: string; count?: number }

export const optionValue = (o: Option) => (typeof o === 'string' ? o : o.value)
export const optionLabel = (o: Option) => (typeof o === 'string' ? o : o.label)
export const optionCount = (o: Option) => (typeof o === 'string' ? undefined : o.count)

// withCounts attaches facet counts to options, matching values case-insensitively (as the API
// filters do). Options without a facet count 0; without facets the options are unchanged.
export function withCounts(options: Option[] | undefined, facets: { key: string; count: number }[] | undefined): Option[] | undefined {
  if (!options || !facets) return options
  const counts = new Map(facets.map((f) => [f.key.toLowerCase(), f.count]))
  return options.map((o) => ({ value: optionValue(o), label: optionLabel(o), count: counts.get(optionValue(o).toLowerCase()) ?? 0 }))
}

// subscriptionOptions labels subscriptions by display name and keeps the ID as the value.
export function subscriptionOptions(subs: { id: string; name?: string }[] | undefined): { value: string; label: string }[] | undefined {
  return subs?.map((s) => ({ value: s.id, label: s.name || s.id }))
}

// subscriptionLabel resolves a subscription ID to its display name when known.
export function subscriptionLabel(subs: { id: string; name?: string }[] | undefined, id: string): string {
  return subs?.find((s) => s.id === id)?.name || id
}

// multiFilterChips lists one chip per selected value of the multi-select filters, labelled with the option's display text.
export function multiFilterChips<K extends string>(
  specs: { key: K; label: string }[],
  values: Record<K, string[]>,
  options: Record<K, Option[] | undefined>,
): ActiveFilter[] {
  return specs.flatMap(({ key, label }) =>
    values[key].map((value) => {
      const o = options[key]?.find((x) => optionValue(x) === value)
      return { key, label, value, valueLabel: o ? optionLabel(o) : undefined }
    }),
  )
}
