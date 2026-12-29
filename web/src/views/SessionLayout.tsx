import { Suspense, useState } from 'react'
import { Link as RouterLink, NavLink, Navigate, Outlet, useLocation, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  Box,
  Breadcrumbs,
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogContentText,
  DialogTitle,
  Link,
  Menu,
  MenuItem,
  Tab,
  Tabs,
  Typography,
} from '@mui/material'
import DeleteIcon from '@mui/icons-material/DeleteOutline'
import DownloadIcon from '@mui/icons-material/FileDownloadOutlined'
import { api } from '../api/client'
import { ErrorState, Loading, PageHeader, StatusChip } from '../components/common'
import { RouteErrorBoundary } from '../components/ErrorBoundary'
import { formatDate, sessionName } from '../format'
import { sourceTabs } from '../sourceTabs'
import { SessionTitleContext } from '../usePageTitle'

const formats = [
  { id: 'xlsx', label: 'Excel (.xlsx)' },
  { id: 'csv', label: 'CSV (.zip)' },
  { id: 'json', label: 'JSON' },
  { id: 'sarif', label: 'SARIF' },
] as const

export function useSessionId(): string {
  const { id } = useParams()
  return id ?? ''
}

export function SessionLayout() {
  const id = useSessionId()
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const overview = useQuery({ queryKey: ['overview', id], queryFn: () => api.overview(id), refetchInterval: (q) => (q.state.data?.session.status === 'running' ? 5000 : false) })
  const [anchor, setAnchor] = useState<HTMLElement | null>(null)
  const [confirm, setConfirm] = useState(false)
  const del = useMutation({
    mutationFn: () => api.deleteSession(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['sessions'] })
      void qc.invalidateQueries({ queryKey: ['trends'] })
      navigate('/')
    },
  })

  if (overview.error) return <ErrorState error={overview.error} />
  if (!overview.data) return <Loading />
  const s = overview.data.session
  const base = `/sessions/${encodeURIComponent(id)}`
  // Plugin-only scans record no resources or recommendations, so those tabs are hidden and their routes land on Plugins.
  const pluginOnly = s.kind === 'plugin'
  if (pluginOnly && ['overview', 'recommendations', 'resources'].includes(tabValue(pathname))) {
    return <Navigate to={`${base}/plugins`} replace />
  }

  return (
    <>
      <Breadcrumbs aria-label="Breadcrumb" sx={{ mb: 1 }}>
        <Link component={RouterLink} to="/">
          Sessions
        </Link>
        <Typography color="text.primary">{sessionName(s)}</Typography>
      </Breadcrumbs>
      <PageHeader title={sessionName(s)}>
        <StatusChip status={s.status} />
        <Button variant="outlined" startIcon={<DownloadIcon />} onClick={(e) => setAnchor(e.currentTarget)} aria-haspopup="menu" aria-expanded={!!anchor}>
          Export
        </Button>
        <Menu anchorEl={anchor} open={!!anchor} onClose={() => setAnchor(null)}>
          {formats.map((f) => (
            <MenuItem key={f.id} component="a" href={api.exportUrl(id, f.id)} download onClick={() => setAnchor(null)}>
              {f.label}
            </MenuItem>
          ))}
        </Menu>
        <Button variant="outlined" color="error" startIcon={<DeleteIcon />} onClick={() => setConfirm(true)} disabled={s.status === 'running'}>
          Delete
        </Button>
      </PageHeader>
      <Typography variant="body2" color="text.secondary" sx={{ mb: 2, wordBreak: 'break-all' }}>
        {formatDate(s.startedAt)} · {s.scopeId ?? s.id} · {s.kind} · azqr {s.azqrVersion}
      </Typography>
      {s.errorMessage && (
        <Alert severity={s.status === 'failed' ? 'error' : 'warning'} sx={{ mb: 2 }}>
          {s.errorMessage}
        </Alert>
      )}
      <Box component="nav" aria-label="Session sections" sx={{ borderBottom: 1, borderColor: 'divider', mb: 2 }}>
        <Tabs value={tabValue(pathname)} variant="scrollable">
          {!pluginOnly && <Tab label="Overview" value="overview" component={NavLink} to={base} end />}
          {!pluginOnly && <Tab label="Recommendations" value="recommendations" component={NavLink} to={`${base}/recommendations`} />}
          {!pluginOnly && <Tab label="Resources" value="resources" component={NavLink} to={`${base}/resources`} />}
          {sourceTabs
            .filter((t) => t.count(overview.data.sourceCounts) > 0 || t.value === tabValue(pathname))
            .map((t) => (
              <Tab key={t.value} label={t.label} value={t.value} component={NavLink} to={`${base}/${t.path}`} />
            ))}
          <Tab label="Scope" value="scope" component={NavLink} to={`${base}/scope`} />
          <Tab label="Stats" value="stats" component={NavLink} to={`${base}/stats`} />
        </Tabs>
      </Box>
      <SessionTitleContext.Provider value={sessionName(s)}>
        <RouteErrorBoundary>
          <Suspense fallback={<Loading />}>
            <Outlet />
          </Suspense>
        </RouteErrorBoundary>
      </SessionTitleContext.Provider>

      <Dialog open={confirm} onClose={() => setConfirm(false)} aria-labelledby="delete-title">
        <DialogTitle id="delete-title">Delete this session?</DialogTitle>
        <DialogContent>
          <DialogContentText>
            Session {s.id} and all of its resources and recommendations will be permanently removed from the store. This cannot be undone.
          </DialogContentText>
          {del.error && <ErrorState error={del.error} />}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setConfirm(false)}>Cancel</Button>
          <Button color="error" variant="contained" onClick={() => del.mutate()} disabled={del.isPending}>
            Delete session
          </Button>
        </DialogActions>
      </Dialog>
    </>
  )
}

const inSection = (path: string, section: string) => path.endsWith(`/${section}`) || path.includes(`/${section}/`)

function tabValue(p: string): string {
  const src = sourceTabs.find((t) => inSection(p, t.path))
  if (src) return src.value
  return ['recommendations', 'scope', 'stats', 'resources'].find((section) => inSection(p, section)) ?? 'overview'
}
