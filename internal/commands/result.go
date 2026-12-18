package commands

import (
	"fmt"
	"net/http"

	"github.com/ajromen/LSM-KV-Engine/pkg/apperr"
)

type Kind int

const (
	KindSuccess Kind = iota
	KindError
	KindSpecial
)

type Result struct {
	Text string
	Kind Kind
	Err  error
}

func OK(format string, a ...any) Result {
	return Result{Text: fmt.Sprintf(format, a...), Kind: KindSuccess}
}

func Fail(format string, a ...any) Result {
	return Result{Text: fmt.Sprintf(format, a...), Kind: KindError}
}

func FailErr(prefix string, err error) Result {
	return Result{Text: prefix + err.Error(), Kind: KindError, Err: err}
}

func (r Result) HTTPStatus() int {
	if r.Kind != KindError {
		return http.StatusOK
	}
	if r.Err != nil {
		return apperr.HTTPStatus(r.Err)
	}
	return http.StatusBadRequest
}
