import { lazy, type ComponentType } from 'react'
import { Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { SessionLayout } from './views/SessionLayout'
import { NotFound } from './views/NotFound'

const lazyView = <K extends string>(load: () => Promise<Record<K, ComponentType>>, name: K) =>
  lazy(() => load().then((m) => ({ default: m[name] })))

// Each view is its own chunk, fetched on first navigation. The Suspense fallbacks live in
// Layout and SessionLayout, inside their error boundaries.
const CompareView = lazyView(() => import('./views/CompareView'), 'CompareView')
const OverviewView = lazyView(() => import('./views/OverviewView'), 'OverviewView')
const RecommendationsView = lazyView(() => import('./views/RecommendationsView'), 'RecommendationsView')
const PluginsView = lazyView(() => import('./views/PluginsView'), 'PluginsView')
const ResourceDetailView = lazyView(() => import('./views/ResourceDetailView'), 'ResourceDetailView')
const ResourcesView = lazyView(() => import('./views/ResourcesView'), 'ResourcesView')
const ScanView = lazyView(() => import('./views/ScanView'), 'ScanView')
const ScopeView = lazyView(() => import('./views/ScopeView'), 'ScopeView')
const StatsView = lazyView(() => import('./views/StatsView'), 'StatsView')
const SessionsView = lazyView(() => import('./views/SessionsView'), 'SessionsView')
const AdvisorView = lazyView(() => import('./views/SourceViews'), 'AdvisorView')
const ArcSqlView = lazyView(() => import('./views/SourceViews'), 'ArcSqlView')
const CostsView = lazyView(() => import('./views/SourceViews'), 'CostsView')
const DefenderView = lazyView(() => import('./views/SourceViews'), 'DefenderView')
const PolicyView = lazyView(() => import('./views/SourceViews'), 'PolicyView')

export function App() {
  return (
    <Routes>
      <Route element={<Layout />}>
        <Route index element={<SessionsView />} />
        <Route path="sessions/:id" element={<SessionLayout />}>
          <Route index element={<OverviewView />} />
          <Route path="recommendations" element={<RecommendationsView />} />
          <Route path="resources" element={<ResourcesView />} />
          <Route path="resources/detail" element={<ResourceDetailView />} />
          <Route path="advisor" element={<AdvisorView />} />
          <Route path="defender" element={<DefenderView />} />
          <Route path="policy" element={<PolicyView />} />
          <Route path="arc-sql" element={<ArcSqlView />} />
          <Route path="costs" element={<CostsView />} />
          <Route path="plugins" element={<PluginsView />} />
          <Route path="scope" element={<ScopeView />} />
          <Route path="stats" element={<StatsView />} />
        </Route>
        <Route path="compare" element={<CompareView />} />
        <Route path="scan" element={<ScanView />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
