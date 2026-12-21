// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import "net/http"

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	list, err := s.cfg.Service.ListPlugins(r.Context())
	writeResult(w, list, err)
}

func (s *Server) handleSessionPlugins(w http.ResponseWriter, r *http.Request) {
	list, err := s.cfg.Service.ListSessionPlugins(r.Context(), r.PathValue("id"))
	writeResult(w, list, err)
}

func (s *Server) handlePluginTable(w http.ResponseWriter, r *http.Request) {
	table, err := s.cfg.Service.PluginTable(r.Context(), r.PathValue("id"), r.PathValue("plugin"), r.PathValue("sheet"))
	writeResult(w, table, err)
}
