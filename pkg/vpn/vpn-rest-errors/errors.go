// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_errors

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xos"
)

const RestartExitCode = xos.EX_TEMPFAIL

var (
	ErrKoApp                  = errors.New("ko app")
	ErrNilResponse            = errors.New("rest: nil response")
	ErrCompleteUpgrade        = errors.New("complete upgrade")
	ErrRestartCompleteUpgrade = NewRestart(ErrCompleteUpgrade)
	ExitCompleteUpgrade       = xerrors.NewExitError(RestartExitCode,
		ErrRestartCompleteUpgrade)
	ErrRecheckin        = errors.New("re-checkin w/ registry")
	ErrRestartRecheckin = NewRestart(ErrRecheckin)
	ExitRecheckin       = xerrors.NewExitError(RestartExitCode,
		ErrRestartRecheckin)
	ErrAlreadyPendingApproval = errors.New("already pending approval")
	ErrAlreadySubscribed      = errors.New("already subscribed")
	ErrNameInUse              = errors.New("name in use")
	ErrNone                   = errors.New("none")
	ErrNotAllowed             = errors.New("not allowed")
	ErrUnauthorized           = errors.New("unauthorized")
	ErrUnprocessable          = errors.New("unprocessable")
	ErrVcsMatch               = errors.New("upgrade required")
)

func AlreadyPendingApproval(args ...any) error {
	return xerrors.Label(ErrAlreadyPendingApproval, args...)
}

func AlreadySubscribed(args ...any) error {
	return xerrors.Label(ErrAlreadySubscribed, args...)
}

func NameInUse(args ...any) error {
	return xerrors.Label(ErrNameInUse, args...)
}

func NeedsRestart(err error) bool {
	return errors.Is(err, ErrCompleteUpgrade) ||
		errors.Is(err, ErrRecheckin)
}

func NotAllowed(args ...any) error {
	return xerrors.Label(ErrNotAllowed, args...)
}

func Unauthorized(args ...any) error {
	return xerrors.Label(ErrUnauthorized, args...)
}

func ReportErr(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	var code int
	if xerrors.IsIncomplete(err) ||
		xerrors.IsInvalid(err) ||
		xerrors.IsRange(err) {
		code = http.StatusBadRequest
	} else if xerrors.IsNotFound(err) {
		code = http.StatusNotFound
	} else if xerrors.IsUnavailable(err) {
		code = http.StatusConflict
	} else if xerrors.IsBroken(err) {
		code = http.StatusInternalServerError
	} else if errors.Is(err, ErrUnauthorized) {
		code = http.StatusUnauthorized
	} else if errors.Is(err, ErrAlreadySubscribed) {
		code = http.StatusGone
	} else if errors.Is(err, ErrAlreadyPendingApproval) {
		code = http.StatusConflict
	} else if errors.Is(err, ErrNameInUse) {
		code = http.StatusForbidden
	} else if errors.Is(err, ErrNone) {
		code = http.StatusNoContent
	} else if errors.Is(err, ErrNotAllowed) {
		code = http.StatusMethodNotAllowed
	} else if errors.Is(err, ErrUnprocessable) {
		code = http.StatusUnprocessableEntity
	} else if errors.Is(err, ErrVcsMatch) {
		code = http.StatusUpgradeRequired
	} else if errors.Is(err, fs.ErrNotExist) {
		code = http.StatusNotFound
	} else if errors.Is(err, fs.ErrPermission) {
		code = http.StatusForbidden
	} else {
		code = http.StatusInternalServerError
	}
	http.Error(w, err.Error(), code)
}

func ReportAlreadyPendingApproval(w http.ResponseWriter, args ...any) {
	ReportErr(w, AlreadyPendingApproval(args...))
}

func ReportAlreadySubscribed(w http.ResponseWriter, args ...any) {
	ReportErr(w, AlreadySubscribed(args...))
}

func ReportNameInUse(w http.ResponseWriter, args ...any) {
	ReportErr(w, NameInUse(args...))
}

func ReportNotAllowed(w http.ResponseWriter, args ...any) {
	ReportErr(w, NotAllowed(args...))
}

func ReportUnauthorized(w http.ResponseWriter, args ...any) {
	ReportErr(w, Unauthorized(args...))
}

type Error struct {
	code int
	txt,
	body string
}

func (e *Error) Code() int {
	return e.code
}

func (e *Error) Error() string {
	if len(e.body) == 0 {
		return e.txt
	}
	return fmt.Sprint(e.txt, ", ", e.body)
}

func New(code int, txt, body string) *Error {
	return &Error{code, txt, body}
}

type Restart struct {
	err error
}

func NewRestart(err error) Restart {
	return Restart{err}
}

func (e Restart) Error() (s string) {
	if e.err != nil {
		s = fmt.Sprint("restart required: ", e.err)
	}
	return
}

func (e Restart) Unwrap() error {
	return e.err
}
