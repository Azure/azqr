// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azqr/internal/service"
)

const sseHeartbeat = 15 * time.Second

func (s *Server) handleListScans(w http.ResponseWriter, _ *http.Request) {
	jobs := s.cfg.Jobs.ListScans()
	if jobs == nil {
		jobs = []service.ScanJob{}
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (s *Server) handleStartScan(w http.ResponseWriter, r *http.Request) {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(strings.ToLower(ct), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, service.KindInvalidArgument, "Content-Type must be application/json")
		return
	}
	var req service.ScanRequest
	if !decodeBody(w, r, &req) {
		return
	}
	job, err := s.cfg.Jobs.StartScan(req)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	w.Header().Set("Location", APIPrefix+"/scans/"+job.ID)
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) handleGetScan(w http.ResponseWriter, r *http.Request) {
	job, err := s.cfg.Jobs.GetScan(r.PathValue("id"))
	writeResult(w, job, err)
}

func (s *Server) handleCancelScan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.cfg.Jobs.CancelScan(id); err != nil {
		writeServiceError(w, err)
		return
	}
	job, err := s.cfg.Jobs.GetScan(id)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleScopes(w http.ResponseWriter, r *http.Request) {
	scopes, err := s.cfg.Jobs.ListScopes(r.Context())
	writeResult(w, scopes, err)
}

// handleScanEvents streams a scan's events as server-sent events: `id` is the event sequence,
// `event` the event type, and `data` the JSON event. A reconnecting client sends Last-Event-ID
// and only receives later events. The stream ends after the finished event.
func (s *Server) handleScanEvents(w http.ResponseWriter, r *http.Request) {
	events, cancel, err := s.cfg.Jobs.SubscribeScan(r.PathValue("id"))
	if err != nil {
		writeServiceError(w, err)
		return
	}
	defer cancel()

	var last int64 = -1
	lastID := r.Header.Get("Last-Event-ID")
	if lastID == "" {
		lastID = r.URL.Query().Get("lastEventId")
	}
	if lastID != "" {
		if n, err := strconv.ParseInt(lastID, 10, 64); err == nil {
			last = n
		}
	}

	rc := http.NewResponseController(w)
	// The stream outlives the server's write timeout.
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil {
		return
	}
	_ = rc.Flush()

	ticker := time.NewTicker(sseHeartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.done:
			return
		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			_ = rc.Flush()
		case ev, ok := <-events:
			if !ok {
				return
			}
			if int64(ev.Seq) <= last {
				continue
			}
			data, err := json.Marshal(ev)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, data); err != nil {
				return
			}
			_ = rc.Flush()
		}
	}
}
