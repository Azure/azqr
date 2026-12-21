import { Alert, AlertTitle, Box, Chip, CircularProgress, Stack, Typography } from '@mui/material'
import ErrorIcon from '@mui/icons-material/ErrorOutline'
import WarningIcon from '@mui/icons-material/WarningAmberOutlined'
import InfoIcon from '@mui/icons-material/InfoOutlined'
import { useTheme } from '@mui/material/styles'
import { ApiError } from '../api/client'

const icons = { High: ErrorIcon, Medium: WarningIcon, Low: InfoIcon } as const

// Impact is conveyed by icon and text as well as colour.
export function ImpactChip({ impact }: { impact: string }) {
  const theme = useTheme()
  const level = (impact in icons ? impact : 'Low') as keyof typeof icons
  const Icon = icons[level]
  const colour = theme.palette[level === 'High' ? 'error' : level === 'Medium' ? 'warning' : 'success'].main
  return (
    <Chip
      size="small"
      variant="outlined"
      icon={<Icon fontSize="small" />}
      label={impact}
      sx={{ color: colour, borderColor: colour, '& .MuiChip-icon': { color: colour } }}
    />
  )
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
  const colour =
    status === 'completed' ? 'success' : status === 'failed' ? 'error' : status === 'partial' || status === 'cancelled' ? 'warning' : 'default'
  return <Chip size="small" color={colour} variant="outlined" label={status} />
}
