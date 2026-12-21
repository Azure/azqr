import { useQuery } from '@tanstack/react-query'
import { Chip, Paper, Stack, Table, TableBody, TableCell, TableContainer, TableRow, Typography } from '@mui/material'
import { api } from '../api/client'
import { ErrorState, Loading } from '../components/common'
import { useSessionId } from './SessionLayout'
import { usePageTitle } from '../usePageTitle'

export function ScopeView() {
  usePageTitle('Scope')
  const id = useSessionId()
  const { data, error } = useQuery({ queryKey: ['overview', id], queryFn: () => api.overview(id) })
  if (error) return <ErrorState error={error} />
  if (!data) return <Loading />
  const s = data.session
  const p = s.params
  // Plugin-only scans run a reduced pipeline: no resource scanners and only the plugin stage.
  const pluginOnly = s.kind === 'plugin'
  const noScanners = pluginOnly ? 'None (plugin-only scan)' : 'All'
  const rows: [string, string[] | string | undefined][] = [
    ['Scope ID', s.scopeId],
    ['Tenant', s.tenantId],
    ['Management groups', p.managementGroups],
    ['Subscriptions', p.subscriptions],
    ['Resource groups', p.resourceGroups],
    ['Scanners', pluginOnly ? undefined : p.scannerKeys],
    ['Stages', pluginOnly ? ['plugins'] : p.enabledStages],
  ]

  return (
    <Paper variant="outlined">
      <Typography variant="h3" component="h2" sx={{ p: 2, pb: 1 }}>
        Scope
      </Typography>
      <TableContainer>
        <Table size="small" aria-label="Session scope">
          <TableBody>
            {rows.map(([label, value]) => {
              const list = Array.isArray(value) ? value : value ? [value] : []
              return (
                <TableRow key={label}>
                  <TableCell component="th" scope="row" sx={{ width: 200, verticalAlign: 'top' }}>
                    {label}
                  </TableCell>
                  <TableCell sx={{ wordBreak: 'break-all' }}>
                    {list.length === 0 ? (
                      <Typography color="text.secondary">{label === 'Scanners' ? noScanners : '–'}</Typography>
                    ) : (
                      <Stack direction="row" useFlexGap spacing={1} sx={{ flexWrap: 'wrap' }}>
                        {list.map((v) => (
                          <Chip key={v} variant="outlined" size="small" label={v} sx={{ borderColor: 'grey.600', maxWidth: '100%' }} />
                        ))}
                      </Stack>
                    )}
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      </TableContainer>
    </Paper>
  )
}
