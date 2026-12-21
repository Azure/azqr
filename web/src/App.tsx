import { lazy } from 'react'
import { Route, Routes } from 'react-router-dom'
import { Layout } from './components/Layout'
import { SessionLayout } from './views/SessionLayout'
import { NotFound } from './views/NotFound'

// Each view is its own chunk, fetched on first navigation. The Suspense fallbacks live in
// Layout and SessionLayout, inside their error boundaries.
const CompareView = lazy(() => import('./views/CompareView').then((m) => ({ default: m.CompareView })))
const OverviewView = lazy(() => import('./views/OverviewView').then((m) => ({ default: m.OverviewView })))
const RecommendationsView = lazy(() => import('./views/RecommendationsView').then((m) => ({ default: m.RecommendationsView })))
const PluginsView = lazy(() => import('./views/PluginsView').then((m) => ({ default: m.PluginsView })))
const ResourceDetailView = lazy(() => import('./views/ResourceDetailView').then((m) => ({ default: m.ResourceDetailView })))
const ResourcesView = lazy(() => import('./views/ResourcesView').then((m) => ({ default: m.ResourcesView })))
const ScanView = lazy(() => import('./views/ScanView').then((m) => ({ default: m.ScanView })))
const SessionsView = lazy(() => import('./views/SessionsView').then((m) => ({ default: m.SessionsView })))
const AdvisorView = lazy(() => import('./views/SourceViews').then((m) => ({ default: m.AdvisorView })))
const ArcSqlView = lazy(() => import('./views/SourceViews').then((m) => ({ default: m.ArcSqlView })))
const CostsView = lazy(() => import('./views/SourceViews').then((m) => ({ default: m.CostsView })))
const DefenderView = lazy(() => import('./views/SourceViews').then((m) => ({ default: m.DefenderView })))
const PolicyView = lazy(() => import('./views/SourceViews').then((m) => ({ default: m.PolicyView })))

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
        </Route>
        <Route path="compare" element={<CompareView />} />
        <Route path="scan" element={<ScanView />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}
