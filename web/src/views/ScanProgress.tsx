import { useEffect, useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Box, Button, Link, List, ListItem, ListItemIcon, ListItemText, Paper, Stack, Typography } from '@mui/material'
import CheckIcon from '@mui/icons-material/CheckCircleOutline'
import ErrorIcon from '@mui/icons-material/ErrorOutline'
import SkipIcon from '@mui/icons-material/SkipNextOutlined'
import StopIcon from '@mui/icons-material/StopCircleOutlined'
import { CircularProgress } from '@mui/material'
import { api } from '../api/client'
import { ErrorState, Loading, StatusChip } from '../components/common'
import { formatDuration } from '../format'
import { isFinished, useScanJob } from './useScanJob'

function Elapsed({ since }: { since: string }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(t)
  }, [])
  return <>{formatDuration(Math.max(0, now - new Date(since).getTime()))}</>
}

const stageIcon = {
  running: <CircularProgress size={20} aria-hidden />,
  executed: <CheckIcon color="success" />,
  skipped: <SkipIcon color="disabled" />,
  failed: <ErrorIcon color="error" />,
} as const

export function ScanProgress({ id }: { id: string }) {
  const qc = useQueryClient()
  const { data: job, error } = useScanJob(id)
  const cancel = useMutation({
    mutationFn: () => api.cancelScan(id),
    onSuccess: (j) => qc.setQueryData(['scan', id], j),
  })

  if (error) return <ErrorState error={error} />
  if (!job) return <Loading label="Loading scan" />
  const done = isFinished(job)

  return (
    <Paper variant="outlined" sx={{ p: 2 }} aria-label="Scan progress" component="section">
      <Stack direction="row" spacing={1.5} sx={{ alignItems: 'center', mb: 1, flexWrap: 'wrap' }} useFlexGap>
        <Typography variant="h3" component="h2" sx={{ flexGrow: 1 }}>
          Scan progress
        </Typography>
        <StatusChip status={job.status} />
        {!done && (
          <Button color="error" variant="outlined" startIcon={<StopIcon />} onClick={() => cancel.mutate()} disabled={cancel.isPending}>
            Cancel scan
          </Button>
        )}
      </Stack>
      {cancel.error && <ErrorState error={cancel.error} />}
      <List dense aria-live="polite" aria-label="Scan stages">
        {job.stages.length === 0 && (
          <ListItem>
            <ListItemText primary="Starting…" />
          </ListItem>
        )}
        {job.stages.map((s) => (
          <ListItem key={`${s.position}-${s.stage}`}>
            <ListItemIcon sx={{ minWidth: 36 }}>{stageIcon[s.status]}</ListItemIcon>
            <ListItemText
              primary={`${s.position}/${s.total} ${s.stage}`}
              secondary={
                s.status === 'running' ? (
                  <>
                    running · <Elapsed since={s.startedAt} />
                  </>
                ) : (
                  `${s.status}${s.durationMs !== undefined ? ` · ${formatDuration(s.durationMs)}` : ''}${s.error ? ` · ${s.error}` : ''}`
                )
              }
            />
          </ListItem>
        ))}
      </List>
      {job.error && (
        <Alert severity="error" sx={{ mt: 1 }}>
          {job.error}
        </Alert>
      )}
      {done && (
        <Box sx={{ mt: 1.5 }}>
          {job.sessionId ? (
            <Link component={RouterLink} to={`/sessions/${encodeURIComponent(job.sessionId)}`}>
              Open the session
            </Link>
          ) : (
            <Typography color="text.secondary">No session was recorded for this scan.</Typography>
          )}
        </Box>
      )}
    </Paper>
  )
}
