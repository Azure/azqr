// Copyright (c) Microsoft Corporation.
// Licensed under the MIT License.

package service

import (
	"errors"
	"fmt"

	"github.com/Azure/azqr/internal/store"
)

// Typed service errors. Front ends map them to transport codes with errors.Is (or Kind) and
// never need to match message text.
var (
	// ErrNotFound means a requested session, resource, or scan does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInvalidArgument means a filter, sort column, or other request value is invalid.
	ErrInvalidArgument = errors.New("invalid argument")
	// ErrConflict means the request conflicts with current state, such as deleting a running
	// session or starting a scan while another is active.
	ErrConflict = errors.New("conflict")
	// ErrUnavailable means a backing dependency, such as the session store, cannot serve the
	// request.
	ErrUnavailable = errors.New("unavailable")
)

// Error kind names returned by Kind.
const (
	KindNotFound        = "not_found"
	KindInvalidArgument = "invalid_argument"
	KindConflict        = "conflict"
	KindUnavailable     = "unavailable"
	KindInternal        = "internal"
)

// Kind classifies err into one of the Kind* constants, or KindInternal for untyped errors.
func Kind(err error) string {
	switch {
	case errors.Is(err, ErrNotFound):
		return KindNotFound
	case errors.Is(err, ErrInvalidArgument):
		return KindInvalidArgument
	case errors.Is(err, ErrConflict):
		return KindConflict
	case errors.Is(err, ErrUnavailable):
		return KindUnavailable
	default:
		return KindInternal
	}
}

// typedError keeps the underlying message while matching one of the sentinel kinds.
type typedError struct {
	kind error
	err  error
}

func (e *typedError) Error() string   { return e.err.Error() }
func (e *typedError) Unwrap() []error { return []error{e.kind, e.err} }
func newError(kind error, format string, args ...any) error {
	return &typedError{kind: kind, err: fmt.Errorf(format, args...)}
}

// translate maps store errors onto service error kinds and leaves other errors untouched.
func translate(err error) error {
	switch {
	case err == nil:
		return nil
	case Kind(err) != KindInternal:
		return err
	case errors.Is(err, store.ErrNotFound):
		return &typedError{kind: ErrNotFound, err: err}
	case errors.Is(err, store.ErrInvalidSort), errors.Is(err, store.ErrInvalidArgument):
		return &typedError{kind: ErrInvalidArgument, err: err}
	default:
		return err
	}
}
