import { useEffect, useRef } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type JobEvent, type ScanJob } from '../api/client'

export const isFinished = (j?: ScanJob) => !!j && j.status !== 'running'

// Follows one scan: loads its current state, then applies live events from the SSE stream. The stream
// is closed on `finished` because EventSource would otherwise reconnect and replay.
export function useScanJob(id: string | undefined) {
  const qc = useQueryClient()
  const key = ['scan', id]
  const job = useQuery({ queryKey: key, queryFn: () => api.scan(id!), enabled: !!id })
  const running = job.data?.status === 'running'
  const lastSeq = useRef(0)

  useEffect(() => {
    if (!id || !running) return
    const url = `${api.scanEventsUrl(id)}${lastSeq.current ? `?lastEventId=${lastSeq.current}` : ''}`
    const es = new EventSource(url)
    const onEvent = (ev: MessageEvent<string>) => {
      let e: JobEvent
      try {
        e = JSON.parse(ev.data) as JobEvent
      } catch {
        return
      }
      lastSeq.current = e.seq
      qc.setQueryData(['scan', id], e.job)
      if (e.type === 'finished') {
        es.close()
        void qc.invalidateQueries({ queryKey: ['scans'] })
        void qc.invalidateQueries({ queryKey: ['sessions'] })
        void qc.invalidateQueries({ queryKey: ['trends'] })
        void api.scan(id).then((j) => qc.setQueryData(['scan', id], j))
      }
    }
    for (const t of ['started', 'session', 'stage', 'finished']) es.addEventListener(t, onEvent as EventListener)
    return () => es.close()
  }, [id, running, qc])

  return job
}
