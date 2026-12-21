import type { components } from './schema'

type S = components['schemas']
export type Session = S['Session']
export type SessionListItem = S['SessionListItem']
export type Overview = S['Overview']
export type Resource = S['Resource']
export type Recommendation = S['Recommendation']
export type RecommendationGroup = S['RecommendationGroup']
export type ResourceDetail = S['ResourceDetail']
export type FilterOptions = S['FilterOptions']
export type FacetCount = S['FacetCount']
export type TrendPoint = S['TrendPoint']
export type Comparison = S['Comparison']
export type FindingComparison = S['FindingComparison']
export type FindingChange = S['FindingChange']
export type ScanRequest = S['ScanRequest']
export type ScanJob = S['ScanJob']
export type JobEvent = S['JobEvent']
export type ScopeList = S['ScopeList']
export type Info = S['Info']
export type PageMeta = S['PageMeta']
export type Page<T> = PageMeta & { items: T[] }
export type SourceCounts = S['SourceCounts']
export type SourceFilterOptions = S['SourceFilterOptions']
export type AdvisorRecommendation = S['AdvisorRecommendation']
export type DefenderPlan = S['DefenderPlan']
export type DefenderRecommendation = S['DefenderRecommendation']
export type PolicyResult = S['PolicyResult']
export type ArcSQLInstance = S['ArcSqlInstance']
export type CostItem = S['CostItem']
export type CostSummary = S['CostSummary']
export type PluginInfo = S['PluginInfo']
export type PluginRun = S['PluginRun']
export type PluginTable = S['PluginTable']

export type ErrorCode = S['Error']['error']['code']

export class ApiError extends Error {
  readonly status: number
  readonly code: ErrorCode | 'network'

  constructor(status: number, code: ErrorCode | 'network', message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

const base = '/api/v1'

// query builds a query string, skipping empty values. Arrays become repeated params.
export function query(params: object): string {
  const sp = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    if (Array.isArray(v)) {
      for (const item of v) if (item !== '') sp.append(k, String(item))
      continue
    }
    if (v === undefined || v === null || v === '' || v === false) continue
    sp.set(k, String(v))
  }
  const s = sp.toString()
  return s ? `?${s}` : ''
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response
  try {
    res = await fetch(base + path, { credentials: 'same-origin', ...init })
  } catch {
    throw new ApiError(0, 'network', 'Cannot reach the azqr server.')
  }
  if (!res.ok) {
    let code: ErrorCode = 'internal'
    let message = res.statusText
    try {
      const body = (await res.json()) as S['Error']
      code = body.error.code
      message = body.error.message
    } catch {
      // keep the status text
    }
    throw new ApiError(res.status, code, message)
  }
  if (res.status === 204) return undefined as T
  return (await res.json()) as T
}

export interface Paging {
  limit?: number
  offset?: number
  sortBy?: string
  sortDesc?: boolean
}

// Multi-value filters accept a list; the values are OR-ed.
type Multi = string | string[]

export interface RecommendationFilters extends Paging {
  impact?: Multi
  category?: Multi
  source?: Multi
  resourceType?: Multi
  subscriptionId?: Multi
  resourceGroup?: Multi
  recommendationId?: string
  resourceId?: string
  search?: string
}

export interface ResourceFilters extends Paging {
  type?: Multi
  subscriptionId?: Multi
  resourceGroup?: Multi
  location?: Multi
  search?: string
}

export interface SourceFilters extends Paging {
  subscriptionId?: string
  search?: string
  category?: string
  impact?: string
  type?: string
  tier?: string
  severity?: string
  resourceType?: string
  complianceState?: string
  policy?: string
  status?: string
  edition?: string
  service?: string
}

export interface SessionFilters extends Paging {
  scopeId?: string
  status?: string
  kind?: string
  // since and until are RFC 3339 times bounding startedAt (inclusive).
  since?: string
  until?: string
}

export interface CompareFilters {
  source: string
  target: string
  section?: 'resources' | 'recommendations'
  changeType?: string
  resourceType?: string
  impact?: string
  category?: string
  search?: string
  limit?: number
  offset?: number
}

export interface CompareFindingFilters {
  source: string
  target: string
  change?: '' | FindingChange['change']
  impact?: string
  category?: string
  resourceType?: string
  search?: string
  limit?: number
  offset?: number
}

const enc = encodeURIComponent

export const api = {
  info: () => request<Info>('/info'),
  sessions: (f: SessionFilters) => request<Page<SessionListItem>>(`/sessions${query(f)}`),
  session: (id: string) => request<Session>(`/sessions/${enc(id)}`),
  overview: (id: string) => request<Overview>(`/sessions/${enc(id)}/overview`),
  resources: (id: string, f: ResourceFilters) => request<Page<Resource>>(`/sessions/${enc(id)}/resources${query(f)}`),
  recommendations: (id: string, f: RecommendationFilters) =>
    request<Page<Recommendation>>(`/sessions/${enc(id)}/recommendations${query(f)}`),
  recommendationGroups: (id: string, f: RecommendationFilters) =>
    request<Page<RecommendationGroup>>(`/sessions/${enc(id)}/recommendations/grouped${query(f)}`),
  resourceDetail: (id: string, resourceId: string) => request<ResourceDetail>(`/sessions/${enc(id)}/resource${query({ resourceId })}`),
  filters: (id: string) => request<FilterOptions>(`/sessions/${enc(id)}/filters`),
  sourceFilters: (id: string) => request<SourceFilterOptions>(`/sessions/${enc(id)}/source-filters`),
  advisor: (id: string, f: SourceFilters) => request<Page<AdvisorRecommendation>>(`/sessions/${enc(id)}/advisor${query(f)}`),
  defenderPlans: (id: string, f: SourceFilters) => request<Page<DefenderPlan>>(`/sessions/${enc(id)}/defender/plans${query(f)}`),
  defenderRecommendations: (id: string, f: SourceFilters) =>
    request<Page<DefenderRecommendation>>(`/sessions/${enc(id)}/defender/recommendations${query(f)}`),
  policy: (id: string, f: SourceFilters) => request<Page<PolicyResult>>(`/sessions/${enc(id)}/policy${query(f)}`),
  arcSql: (id: string, f: SourceFilters) => request<Page<ArcSQLInstance>>(`/sessions/${enc(id)}/arc-sql${query(f)}`),
  costs: (id: string, f: SourceFilters) => request<Page<CostItem>>(`/sessions/${enc(id)}/costs${query(f)}`),
  costSummary: (id: string, f: SourceFilters) => request<CostSummary>(`/sessions/${enc(id)}/costs/summary${query(f)}`),
  plugins: () => request<S['PluginList']>('/plugins'),
  sessionPlugins: (id: string) => request<S['PluginRunList']>(`/sessions/${enc(id)}/plugins`),
  pluginTable: (id: string, plugin: string, sheet: string) =>
    request<PluginTable>(`/sessions/${enc(id)}/plugins/${enc(plugin)}/sheets/${enc(sheet)}`),
  compare: (f: CompareFilters) => request<Comparison>(`/compare${query(f)}`),
  compareFindings: (f: CompareFindingFilters) => request<FindingComparison>(`/compare/findings${query(f)}`),
  trends: (scope: string, limit = 30) => request<TrendPoint[]>(`/trends${query({ scope, limit })}`),
  deleteSession: (id: string) => request<void>(`/sessions/${enc(id)}?confirm=${enc(id)}`, { method: 'DELETE' }),
  exportUrl: (id: string, format: 'xlsx' | 'csv' | 'json' | 'sarif') => `${base}/sessions/${enc(id)}/export${query({ format })}`,
  scans: () => request<ScanJob[]>('/scans'),
  scan: (id: string) => request<ScanJob>(`/scans/${enc(id)}`),
  startScan: (body: ScanRequest) =>
    request<ScanJob>('/scans', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    }),
  cancelScan: (id: string) => request<ScanJob>(`/scans/${enc(id)}/cancel`, { method: 'POST' }),
  scopes: () => request<ScopeList>('/scopes'),
  scanEventsUrl: (id: string) => `${base}/scans/${enc(id)}/events`,
}
