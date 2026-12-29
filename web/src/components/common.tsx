import { Alert, AlertTitle, Box, Chip, CircularProgress, Stack, Typography } from '@mui/material'
import { useTheme } from '@mui/material/styles'
import { ApiError } from '../api/client'

const impactPalette = { High: 'error', Medium: 'warning', Low: 'success' } as const
const compliancePalette = { noncompliant: 'error', compliant: 'success' } as const
const statusColours = { completed: 'success', failed: 'error', partial: 'warning', cancelled: 'warning' } as const

// Impact is conveyed by text as well as colour.
export function ImpactChip({ impact }: { impact: string }) {
  const theme = useTheme()
  const level = impact === 'High' || impact === 'Medium' ? impact : 'Low'
  const colour = theme.palette[impactPalette[level]].main
  return (
    <Chip
      size="small"
      variant="outlined"
      label={impact}
      sx={{ color: colour, borderColor: colour }}
    />
  )
}

export function ComplianceChip({ state }: { state?: string }) {
  const theme = useTheme()
  if (!state) return <>–</>
  const palette = compliancePalette[state.toLowerCase() as keyof typeof compliancePalette] ?? 'warning'
  const colour = theme.palette[palette].main
  return <Chip size="small" variant="outlined" label={state} sx={{ color: colour, borderColor: colour }} />
}

export function Loading({ label = 'Loading' }: { label?: string }) {
  return (
    <Stack direction="row" spacing={1.5} alignItems="center" role="status" sx={{ py: 4, justifyContent: 'center' }}>
      <CircularProgress size={22} aria-hidden />
      <Typography color="text.secondary">{label}…</Typography>
    </Stack>
  )
}

export function ErrorState({ error }: { error: unknown }) {
  if (error instanceof ApiError && error.code === 'unauthorized') {
    return (
      <Alert severity="warning" role="alert">
        <AlertTitle>Not signed in</AlertTitle>
        Open the URL printed by <code>azqr ui</code> (it contains the launch token), then reload this page.
      </Alert>
    )
  }
  const message = error instanceof Error ? error.message : String(error)
  return (
    <Alert severity="error" role="alert">
      {message}
    </Alert>
  )
}

export function PageHeader({ title, children }: { title: string; children?: React.ReactNode }) {
  return (
    <Box sx={{ display: 'flex', alignItems: 'center', gap: 2, flexWrap: 'wrap', mb: 2 }}>
      <Typography variant="h1" component="h1" sx={{ flexGrow: 1 }}>
        {title}
      </Typography>
      {children}
    </Box>
  )
}

export function StatusChip({ status }: { status: string }) {
  const colour = statusColours[status as keyof typeof statusColours] ?? 'default'
  return <Chip size="small" color={colour} variant="outlined" label={status} />
}
