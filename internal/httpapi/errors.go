// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Azure/azqr/internal/service"
	"github.com/rs/zerolog/log"
)

// ErrorBody is the JSON body of every error response.
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail describes an error. Code is one of not_found, invalid_argument, conflict,
// unavailable, internal (the service kinds) or unauthorized, forbidden, payload_too_large.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Debug().Err(err).Msg("httpapi: writing response failed")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorBody{Error: ErrorDetail{Code: code, Message: message}})
}

// writeServiceError maps a service error onto an HTTP status using its kind. Internal errors
// are logged and reported without details.
func writeServiceError(w http.ResponseWriter, err error) {
	kind := service.Kind(err)
	switch kind {
	case service.KindNotFound:
		writeError(w, http.StatusNotFound, kind, err.Error())
	case service.KindInvalidArgument:
		writeError(w, http.StatusBadRequest, kind, err.Error())
	case service.KindConflict:
		writeError(w, http.StatusConflict, kind, err.Error())
	case service.KindUnavailable:
		writeError(w, http.StatusServiceUnavailable, kind, err.Error())
	default:
		log.Error().Err(err).Msg("httpapi: request failed")
		writeError(w, http.StatusInternalServerError, service.KindInternal, "internal error")
	}
}

// writeResult writes v as a 200 response, or the mapped service error when err is set.
func writeResult(w http.ResponseWriter, v any, err error) {
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func badRequest(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, service.KindInvalidArgument, message)
}

// decodeBody reads a JSON request body strictly: unknown fields and trailing data are errors.
func decodeBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "request body too large")
			return false
		}
		badRequest(w, "invalid request body: "+err.Error())
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		badRequest(w, "invalid request body: unexpected trailing data")
		return false
	}
	return true
}
