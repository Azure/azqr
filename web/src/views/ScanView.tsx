import { useState } from 'react'
import { Link as RouterLink } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  Alert,
  Autocomplete,
  Box,
  Button,
  Checkbox,
  Chip,
  FormControlLabel,
  FormGroup,
  FormLabel,
  Link,
  Paper,
  Radio,
  RadioGroup,
  Stack,
  Switch,
  TextField,
  Typography,
} from '@mui/material'
import PlayIcon from '@mui/icons-material/PlayArrow'
import { api, type PluginInfo, type ScanJob, type ScanRequest } from '../api/client'
import { ErrorState, Loading, PageHeader, StatusChip } from '../components/common'
import { formatDate } from '../format'
import { ScanProgress } from './ScanProgress'
import { usePageTitle } from '../usePageTitle'

// Stages the scan form can toggle, with their CLI defaults (the graph stage always runs).
const stages = [
  { id: 'advisor', def: true },
  { id: 'defender', def: true },
  { id: 'diagnostics', def: true },
  { id: 'defender-recommendations', def: false },
  { id: 'arc', def: false },
  { id: 'policy', def: false },
  { id: 'cost', def: false },
] as const

interface FormState {
  subscriptions: string[]
  managementGroups: string[]
  resourceGroups: string[]
  services: string[]
  stageParams: string[]
  plugins: string[]
  pluginOnly: boolean
  pluginOptions: Record<string, string>
  stages: Record<string, boolean>
  mask: boolean
  xlsx: boolean
  json: boolean
  csv: boolean
}

const initial: FormState = {
  subscriptions: [],
  managementGroups: [],
  resourceGroups: [],
  services: [],
  stageParams: [],
  plugins: [],
  pluginOnly: false,
  pluginOptions: {},
  stages: Object.fromEntries(stages.map((s) => [s.id, s.def])),
  mask: true,
  xlsx: false,
  json: false,
  csv: false,
}

export function buildScanRequest(f: FormState, catalog: PluginInfo[] = []): ScanRequest {
  const req: ScanRequest = { mask: f.mask }
  if (f.subscriptions.length) req.subscriptions = f.subscriptions
  if (f.managementGroups.length) req.managementGroups = f.managementGroups
  if (f.resourceGroups.length) req.resourceGroups = f.resourceGroups
  if (f.plugins.length) req.plugins = f.plugins
  if (f.pluginOnly) req.pluginOnly = true

  // Options only count for plugins that are selected and declare them.
  const optionKeys = new Set(catalog.filter((p) => f.plugins.includes(p.name)).flatMap((p) => p.options.map((o) => o.key)))
  const pluginParams = [...optionKeys].flatMap((k) => (f.pluginOptions[k]?.trim() ? [`plugin.${k}=${f.pluginOptions[k].trim()}`] : []))
  const stageParams = [...f.stageParams, ...pluginParams]
  if (stageParams.length) req.stageParams = stageParams

  // Stages and services only shape the full scan; a plugin-only run ignores them.
  if (!f.pluginOnly) {
    if (f.services.length) req.services = f.services
    // Enable what was ticked beyond the defaults and disable defaults that were cleared.
    const sel = stages.flatMap((s) => (f.stages[s.id] && !s.def ? [s.id] : !f.stages[s.id] && s.def ? [`-${s.id}`] : []))
    if (sel.length) req.stages = sel
  }
  if (f.xlsx) req.xlsx = true
  if (f.json) req.json = true
  if (f.csv) req.csv = true
  return req
}

function Multi({ label, value, onChange, options = [], help, getLabel }: {
  label: string
  value: string[]
  onChange: (v: string[]) => void
  options?: string[]
  help?: string
  getLabel?: (v: string) => string
}) {
  return (
    <Autocomplete
      multiple
      freeSolo
      size="small"
      options={options}
      value={value}
      getOptionLabel={(o) => getLabel?.(o) ?? o}
      onChange={(_, v) => onChange(v.map((x) => x.trim()).filter(Boolean))}
      renderTags={(v, getTagProps) => v.map((o, i) => <Chip {...getTagProps({ index: i })} key={o} size="small" label={getLabel?.(o) ?? o} />)}
      renderInput={(params) => <TextField {...params} label={label} helperText={help} />}
    />
  )
}

export function ScanView() {
  usePageTitle('Scan')
  const qc = useQueryClient()
  const [form, setForm] = useState<FormState>(initial)
  const [activeId, setActiveId] = useState<string | undefined>()
  const scopes = useQuery({ queryKey: ['scopes'], queryFn: api.scopes, retry: false })
  const scans = useQuery({ queryKey: ['scans'], queryFn: api.scans })
  const pluginList = useQuery({ queryKey: ['plugins'], queryFn: api.plugins, staleTime: Infinity })
  const catalog = pluginList.data?.items ?? []

  // After a reload, pick up the scan that is still running.
  const running = scans.data?.find((j) => j.status === 'running')
  const current = activeId ?? running?.id
  const busy = !!running

  const start = useMutation({
    mutationFn: () => api.startScan(buildScanRequest(form, catalog)),
    onSuccess: (job) => {
      setActiveId(job.id)
      qc.setQueryData(['scan', job.id], job)
      void qc.invalidateQueries({ queryKey: ['scans'] })
    },
  })

  const set = <K extends keyof FormState>(k: K, v: FormState[K]) => setForm((f) => ({ ...f, [k]: v }))
  const subs = scopes.data?.subscriptions ?? []
  const mgs = scopes.data?.managementGroups ?? []
  const nameOf = (items: { id: string; name: string }[]) => (v: string) => {
    const it = items.find((i) => i.id === v)
    return it && it.name && it.name !== it.id ? `${it.name} (${it.id})` : v
  }

  return (
    <>
      <PageHeader title="Scan" />
      <Stack spacing={3}>
        {current && <ScanProgress id={current} />}

        <Paper component="form" variant="outlined" sx={{ p: 2.5 }} aria-label="Start a scan" onSubmit={(e) => { e.preventDefault(); start.mutate() }}>
          <Typography variant="h3" component="h2" sx={{ mb: 2 }}>
            New scan
          </Typography>
          {scopes.isLoading && <Loading label="Listing subscriptions" />}
          {scopes.error && (
            <Alert severity="warning" sx={{ mb: 2 }}>
              {scopes.error.message} You can still type subscription IDs below.
            </Alert>
          )}
          {scopes.data?.managementGroupsError && (
            <Alert severity="info" sx={{ mb: 2 }}>
              {scopes.data.managementGroupsError} Management group IDs can be typed in manually.
            </Alert>
          )}
          <Stack spacing={2}>
            <Multi
              label="Subscriptions"
              help="Leave empty to scan every subscription you can access."
              value={form.subscriptions}
              onChange={(v) => set('subscriptions', v)}
              options={subs.map((s) => s.id)}
              getLabel={nameOf(subs)}
            />
            <Multi label="Management groups" value={form.managementGroups} onChange={(v) => set('managementGroups', v)} options={mgs.map((s) => s.id)} getLabel={nameOf(mgs)} />
            <Multi label="Resource groups" help="Use together with a single subscription." value={form.resourceGroups} onChange={(v) => set('resourceGroups', v)} />
            {!form.pluginOnly && (
              <>
                <Multi label="Services" help="Scanner keys such as aks or sql (see azqr types). Empty scans all services." value={form.services} onChange={(v) => set('services', v)} />
                <Box component="fieldset" sx={{ border: 0, p: 0, m: 0 }}>
                  <FormLabel component="legend" sx={{ mb: 0.5 }}>
                    Stages
                  </FormLabel>
                  <FormGroup row>
                    {stages.map((s) => (
                      <FormControlLabel
                        key={s.id}
                        label={s.id}
                        control={<Checkbox checked={form.stages[s.id]} onChange={(e) => set('stages', { ...form.stages, [s.id]: e.target.checked })} />}
                      />
                    ))}
                  </FormGroup>
                </Box>

                <Multi label="Stage options" help="Form stage.key=value, for example cost.months=3." value={form.stageParams} onChange={(v) => set('stageParams', v)} />
              </>
            )}

            <PluginPicker
              catalog={catalog}
              loading={pluginList.isLoading}
              error={pluginList.error}
              form={form}
              set={set}
              setForm={setForm}
            />

            <FormGroup row>
              <FormControlLabel label="Mask subscription IDs in report files" control={<Switch checked={form.mask} onChange={(e) => set('mask', e.target.checked)} />} />
            </FormGroup>
            <Box component="fieldset" sx={{ border: 0, p: 0, m: 0 }}>
              <FormLabel component="legend" sx={{ mb: 0.5 }}>
                Also write report files on the server
              </FormLabel>
              <FormGroup row>
                <FormControlLabel label="Excel" control={<Checkbox checked={form.xlsx} onChange={(e) => set('xlsx', e.target.checked)} />} />
                <FormControlLabel label="JSON" control={<Checkbox checked={form.json} onChange={(e) => set('json', e.target.checked)} />} />
                <FormControlLabel label="CSV" control={<Checkbox checked={form.csv} onChange={(e) => set('csv', e.target.checked)} />} />
              </FormGroup>
            </Box>

            {start.error && <ErrorState error={start.error} />}
            <Box>
              <Button type="submit" variant="contained" startIcon={<PlayIcon />} disabled={busy || start.isPending || (form.pluginOnly && form.plugins.length === 0)}>
                {busy ? 'A scan is running' : 'Start scan'}
              </Button>
            </Box>
          </Stack>
        </Paper>

        <RecentScans jobs={scans.data} onSelect={setActiveId} />
      </Stack>
    </>
  )
}

function PluginPicker({ catalog, loading, error, form, set, setForm }: {
  catalog: PluginInfo[]
  loading: boolean
  error: unknown
  form: FormState
  set: <K extends keyof FormState>(k: K, v: FormState[K]) => void
  setForm: React.Dispatch<React.SetStateAction<FormState>>
}) {
  const toggle = (name: string, on: boolean) =>
    setForm((f) => ({ ...f, plugins: on ? [...new Set([...f.plugins, name])] : f.plugins.filter((p) => p !== name) }))
  const selected = catalog.filter((p) => form.plugins.includes(p.name))
  const options = new Map(selected.flatMap((p) => p.options.map((o) => [o.key, o.description] as const)))

  return (
    <Box component="fieldset" sx={{ border: 0, p: 0, m: 0 }}>
      <FormLabel component="legend" sx={{ mb: 0.5 }}>
        Plugins
      </FormLabel>
      {loading && <Loading label="Listing plugins" />}
      {!!error && <ErrorState error={error} />}
      {catalog.length > 0 && (
        <Stack spacing={1.5}>
          <RadioGroup
            row
            aria-label="Plugin run mode"
            value={form.pluginOnly ? 'only' : 'with'}
            onChange={(e) => set('pluginOnly', e.target.value === 'only')}
          >
            <FormControlLabel value="with" control={<Radio />} label="Full scan, plus the selected plugins" />
            <FormControlLabel value="only" control={<Radio />} label="Only the selected plugins" />
          </RadioGroup>
          <Box sx={{ display: 'grid', gap: 1, gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' } }}>
            {catalog.map((p) => {
              const on = form.plugins.includes(p.name)
              return (
                <Paper key={p.name} variant="outlined" sx={{ px: 1.5, py: 0.5, borderColor: on ? 'primary.main' : undefined }}>
                  <FormControlLabel
                    sx={{ alignItems: 'flex-start', m: 0, width: '100%' }}
                    control={<Checkbox checked={on} onChange={(e) => toggle(p.name, e.target.checked)} sx={{ pt: 1 }} />}
                    label={
                      <Box sx={{ pt: 0.75 }}>
                        <Typography component="span" sx={{ fontWeight: 600 }}>
                          {p.name}
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          {p.description}
                        </Typography>
                      </Box>
                    }
                  />
                </Paper>
              )
            })}
          </Box>
          {form.pluginOnly && form.plugins.length === 0 && <Alert severity="info">Select at least one plugin to run on its own.</Alert>}
          {[...options].map(([key, description]) => (
            <TextField
              key={key}
              size="small"
              label={key}
              helperText={description}
              value={form.pluginOptions[key] ?? ''}
              onChange={(e) => set('pluginOptions', { ...form.pluginOptions, [key]: e.target.value })}
            />
          ))}
        </Stack>
      )}
    </Box>
  )
}

function RecentScans({ jobs, onSelect }: { jobs?: ScanJob[]; onSelect: (id: string) => void }) {
  if (!jobs || jobs.length === 0) return null
  return (
    <Paper variant="outlined" sx={{ p: 2 }} component="section" aria-label="Recent scans">
      <Typography variant="h3" component="h2" sx={{ mb: 1 }}>
        Scans since the server started
      </Typography>
      <Stack spacing={1}>
        {jobs.map((j) => (
          <Stack key={j.id} direction="row" spacing={1.5} sx={{ alignItems: 'center' }}>
            <StatusChip status={j.status} />
            <Link component="button" type="button" onClick={() => onSelect(j.id)}>
              {formatDate(j.startedAt)}
            </Link>
            {j.sessionId && (
              <Link component={RouterLink} to={`/sessions/${encodeURIComponent(j.sessionId)}`}>
                session
              </Link>
            )}
          </Stack>
        ))}
      </Stack>
    </Paper>
  )
}
