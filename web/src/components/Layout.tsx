import { Suspense, useEffect, useRef } from 'react'
import { Link as RouterLink, NavLink, Outlet, useLocation } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Alert, AppBar, Box, Button, Chip, Container, IconButton, Toolbar, Tooltip, Typography } from '@mui/material'
import VisibilityIcon from '@mui/icons-material/Visibility'
import VisibilityOffIcon from '@mui/icons-material/VisibilityOff'
import GitHubIcon from '@mui/icons-material/GitHub'
import DarkModeIcon from '@mui/icons-material/DarkMode'
import LightModeIcon from '@mui/icons-material/LightMode'
import { api } from '../api/client'
import { useColorMode } from '../ColorMode'
import { brandGradient } from '../theme/theme'
import { RouteErrorBoundary } from './ErrorBoundary'
import { Loading } from './common'

const nav = [
  { to: '/', label: 'Sessions', end: true },
  { to: '/scan', label: 'Scan', end: false },
  { to: '/compare', label: 'Compare', end: false },
]

export function Layout() {
  const { mode, toggle } = useColorMode()
  const info = useQuery({ queryKey: ['info'], queryFn: api.info })
  const { pathname } = useLocation()
  const toggleLabel = mode === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'
  const main = useRef<HTMLElement>(null)
  const firstPath = useRef(pathname)

  // Announce client-side navigation by moving focus to the new content. Skipped on first load
  // and on query-only changes, which come from filters the user is still operating. The page
  // returns to the top so a new view never opens at the previous scroll position.
  useEffect(() => {
    if (firstPath.current === pathname) return
    firstPath.current = ''
    window.scrollTo(0, 0)
    main.current?.focus({ preventScroll: true })
  }, [pathname])

  return (
    <Box sx={{ minHeight: '100vh', bgcolor: 'background.default' }}>
      <Box
        component="a"
        href="#main"
        sx={{
          position: 'absolute',
          left: -9999,
          '&:focus': { left: 8, top: 8, zIndex: 2000, bgcolor: 'background.paper', p: 1, borderRadius: 1 },
        }}
      >
        Skip to content
      </Box>
      <AppBar position="sticky" color="default" elevation={0} sx={{ bgcolor: 'background.paper', borderBottom: 1, borderColor: 'divider' }}>
        <Toolbar sx={{ gap: 2 }}>
          <Box component={RouterLink} to="/" sx={{ display: 'flex', alignItems: 'center', gap: 1.25, color: 'text.primary', textDecoration: 'none' }}>
            <Box component="img" src="/favicon.svg" alt="" sx={{ width: 32, height: 32, borderRadius: 1 }} />
            <Typography variant="h3" component="span">
              Azure Quick Review
            </Typography>
          </Box>
          <Box component="nav" aria-label="Main" sx={{ display: 'flex', gap: 0.5, ml: 2, flexGrow: 1 }}>
            {nav.map((n) => (
              <Button
                key={n.to}
                component={NavLink}
                to={n.to}
                end={n.end}
                color="inherit"
                sx={{ '&.active': { color: 'primary.main', bgcolor: 'action.selected' } }}
              >
                {n.label}
              </Button>
            ))}
          </Box>
          <Tooltip title="azqr on GitHub">
            <IconButton
              component="a"
              href="https://github.com/Azure/azqr"
              target="_blank"
              rel="noopener noreferrer"
              aria-label="azqr on GitHub"
            >
              <GitHubIcon />
            </IconButton>
          </Tooltip>
          {info.data && (
            <>
              <Chip
                size="small"
                variant="outlined"
                icon={info.data.unmask ? <VisibilityIcon /> : <VisibilityOffIcon />}
                label={info.data.unmask ? 'IDs visible' : 'IDs masked'}
              />
              <Typography variant="body2" color="text.secondary">
                {info.data.version}
              </Typography>
            </>
          )}
          <Tooltip title={toggleLabel}>
            <IconButton onClick={toggle} aria-label={toggleLabel}>
              {mode === 'dark' ? <LightModeIcon /> : <DarkModeIcon />}
            </IconButton>
          </Tooltip>
        </Toolbar>
        <Box aria-hidden sx={{ height: 4, background: brandGradient }} />
      </AppBar>
      {info.data?.unmask && (
        <Alert severity="warning" square role="status">
          Masking is off: subscription IDs are shown in full and exports contain them. Started with <code>--unmask</code>.
        </Alert>
      )}
      <Container id="main" component="main" ref={main} maxWidth="xl" sx={{ py: 3 }} tabIndex={-1}>
        <RouteErrorBoundary>
          <Suspense fallback={<Loading />}>
            <Outlet />
          </Suspense>
        </RouteErrorBoundary>
      </Container>
    </Box>
  )
}
