package apperr

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestWrapAndIs(t *testing.T) {
	cause := errors.New("disk full")
	err := Wrap(CodeInternal, "wal.Put", cause)
	if !errors.Is(err, cause) {
		t.Fatal("expected wrapped cause to be discoverable")
	}
	if !errors.Is(err, ErrInternal) {
		t.Fatal("expected code sentinel to match")
	}
	if got := CodeOf(err); got != CodeInternal {
		t.Fatalf("CodeOf = %q, want %q", got, CodeInternal)
	}
	if got := fmt.Sprint(err); got != "wal.Put: disk full" {
		t.Fatalf("unexpected message %q", got)
	}
}

func TestCodeOfWrapped(t *testing.T) {
	err := fmt.Errorf("handler: %w", New(CodeNotFound, "Get", "key %q", "abc"))
	if got := CodeOf(err); got != CodeNotFound {
		t.Fatalf("CodeOf = %q, want %q", got, CodeNotFound)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Fatal("expected ErrNotFound to match through fmt.Errorf")
	}
	if got := CodeOf(nil); got != "" {
		t.Fatalf("CodeOf(nil) = %q, want empty", got)
	}
}

func TestHTTPStatus(t *testing.T) {
	cases := []struct {
		code Code
		want int
	}{
		{CodeInvalidArgument, http.StatusBadRequest},
		{CodeNotFound, http.StatusNotFound},
		{CodeAlreadyExists, http.StatusConflict},
		{CodeConflict, http.StatusConflict},
		{CodeRateLimited, http.StatusTooManyRequests},
		{CodeUnimplemented, http.StatusNotImplemented},
		{CodeUnavailable, http.StatusServiceUnavailable},
		{CodeInternal, http.StatusInternalServerError},
		{CodeCorruption, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		if got := HTTPStatus(New(tc.code, "op", "msg")); got != tc.want {
			t.Errorf("HTTPStatus(%s) = %d, want %d", tc.code, got, tc.want)
		}
	}
}
