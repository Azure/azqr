import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { api, type JobEvent, type ScanJob } from '../api/client'

export const isFinished = (j?: ScanJob) => !!j && j.status !== 'running'

// Follows one scan: loads its current state, then applies live events from the SSE stream. The stream
// is closed on `finished` because EventSource would otherwise reconnect and replay. When the stream
// fails (for example a 404 after a server restart, which closes it for good) the job is refetched, and
// polled while it still reports running, so a terminal state or the API error reaches the caller.
export function useScanJob(id: string | undefined) {
  const qc = useQueryClient()
  const key = ['scan', id]
  const [streamDown, setStreamDown] = useState(false)
  const job = useQuery({
    queryKey: key,
    queryFn: () => api.scan(id!),
    enabled: !!id,
    refetchInterval: (q) => (streamDown && q.state.data?.status === 'running' ? 3000 : false),
  })
  const running = job.data?.status === 'running'
  const lastSeq = useRef(0)
  const cursorId = useRef(id)

  useEffect(() => {
    if (!id || !running) return
    // Event sequences restart at 1 for each job, so a cursor from the previous scan must not be sent.
    if (cursorId.current !== id) {
      cursorId.current = id
      lastSeq.current = 0
    }
    setStreamDown(false)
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
    es.onerror = () => {
      // EventSource retries on its own unless it is closed; only a closed stream needs polling.
      if (es.readyState === EventSource.CLOSED) setStreamDown(true)
      void qc.invalidateQueries({ queryKey: ['scan', id] })
    }
    for (const t of ['started', 'session', 'stage', 'finished']) es.addEventListener(t, onEvent as EventListener)
    return () => es.close()
  }, [id, running, qc])

  return job
}
