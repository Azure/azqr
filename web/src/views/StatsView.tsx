import { useQuery } from '@tanstack/react-query'
import { Paper, Table, TableBody, TableCell, TableContainer, TableHead, TableRow, Typography } from '@mui/material'
import { api } from '../api/client'
import { ErrorState, Loading, StatusChip } from '../components/common'
import { formatDuration } from '../format'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'

export function StatsView() {
  usePageTitle('Stats')
  const id = useSessionId()
  const { data, error } = useQuery({ queryKey: ['overview', id], queryFn: () => api.overview(id) })
  if (error) return <ErrorState error={error} />
  if (!data) return <Loading />

  return (
    <Paper variant="outlined">
      <Typography variant="h3" component="h2" sx={{ p: 2, pb: 1 }}>
        Stages
      </Typography>
      <TableContainer>
        <Table size="small" aria-label="Stage runs">
          <TableHead>
            <TableRow>
              <TableCell>#</TableCell>
              <TableCell>Stage</TableCell>
              <TableCell>Status</TableCell>
              <TableCell>Duration</TableCell>
              <TableCell>Error</TableCell>
            </TableRow>
          </TableHead>
          <TableBody>
            {data.stages.map((s) => (
              <TableRow key={`${s.position}-${s.stageName}`}>
                <TableCell>{s.position}</TableCell>
                <TableCell>{s.stageName}</TableCell>
                <TableCell>
                  <StatusChip status={s.status} />
                </TableCell>
                <TableCell>{formatDuration(s.durationMs)}</TableCell>
                <TableCell>{s.errorMessage}</TableCell>
              </TableRow>
            ))}
            <TableRow>
              <TableCell colSpan={3} sx={{ fontWeight: 600 }}>
                Total duration
              </TableCell>
              <TableCell sx={{ fontWeight: 600 }}>{formatDuration(data.session.durationMs ?? data.stages.reduce((n, s) => n + (s.durationMs ?? 0), 0))}</TableCell>
              <TableCell />
            </TableRow>
          </TableBody>
        </Table>
      </TableContainer>
    </Paper>
  )
}
