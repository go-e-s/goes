// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_rsvp

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	vpn_rest_errors "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-errors"
)

type Empty = struct{}

var done Empty

type RSVP struct {
	http.ResponseWriter
	Req  *http.Request
	done chan Empty
}

var pool = &sync.Pool{
	New: func() any {
		return &RSVP{
			done: make(chan Empty),
		}
	},
}

func Get() *RSVP {
	return pool.Get().(*RSVP)
}

func (rsvp *RSVP) Done() <-chan struct{} {
	return rsvp.done
}

func (rsvp *RSVP) Fini() {
	rsvp.done <- done
}

// Return [RSVP] to pool.
func (rsvp *RSVP) Put() {
	rsvp.ResponseWriter = nil
	rsvp.Req = nil
	pool.Put(rsvp)
}

// Just return if errors is nil; otherwise,
// [http.Error] with error string
// and appropriate status code.
func (rsvp *RSVP) ReportErr(err error) {
	vpn_rest_errors.ReportErr(rsvp.ResponseWriter, err)
}

// Print “OK” if nil error; otherwise, [RSVP.ReportErr].
func (rsvp *RSVP) ReportOk(err error) {
	if err == nil {
		fmt.Fprintln(rsvp, "OK")
	} else {
		rsvp.ReportErr(err)
	}
}

func (rsvp *RSVP) ReqArgs(cmd string) []string {
	s := strings.TrimPrefix(rsvp.Req.URL.Path, cmd)
	s = strings.TrimPrefix(s, "/")
	if len(s) == 0 {
		return nil
	}
	return strings.Split(s, "/")
}
