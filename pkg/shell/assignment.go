// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"regexp"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

const AssignmentPattern = `^(\w+)(\+?)=(.*)$`

const (
	indexAssignmentAll = iota
	indexAssignmentKey
	indexAssignmentAppend
	indexAssignmentValue
	sizeAssignment
)

var AssignmentRegexp = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(AssignmentPattern)
})

type Assignment []string

func MatchAssignment(s string) (a Assignment, ok bool) {
	a = Assignment(AssignmentRegexp().FindStringSubmatch(s))
	ok = len(a) == sizeAssignment
	return
}

func (a Assignment) indexed(i int) (s string) {
	if i < len(a) {
		s = a[i]
	}
	return
}

func (a Assignment) IsAppend() bool {
	return a.indexed(indexAssignmentAppend) == "+"
}

func (a Assignment) Key() string    { return a.indexed(indexAssignmentKey) }
func (a Assignment) String() string { return a.indexed(indexAssignmentAll) }
func (a Assignment) Value() string  { return a.indexed(indexAssignmentValue) }

func (a Assignment) Tokens() ([]string, error) {
	var tp TokenParser
	var err error
	if tp.Parse(a.Value()) {
		err = xerrors.Incomplete("value")
	}
	return tp.Tokens, err
}
