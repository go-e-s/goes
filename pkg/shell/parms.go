// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
)

const (
	NamedParmPattern      = "^[a-zA-Z_][a-zA-Z0-9_]*"
	PositionalParmPattern = "^[0-9]+"
)

var (
	NamedParmRegexp = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(NamedParmPattern)
	})

	PositionalParmRegexp = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(PositionalParmPattern)
	})
)

// Return parameter name and any remainder.
func ParmName(s string) (string, string) {
	match := NamedParmRegexp().FindString(s)
	return match, s[len(match):]
}

// Return positional parameter and any remainder.
func ParmPosition(s string) (string, string) {
	match := PositionalParmRegexp().FindString(s)
	return match, s[len(match):]
}

type ParmAdder interface {
	Add(Parm) Parm
}

type Parm interface {
	Kind() ParmKind
	Len() int
	String() string
	Strings() []string
	Typeset() []string
}

type ParmKind uint8

const ParmKindReadOnly ParmKind = 1

const (
	ParmKindValue ParmKind = iota << 1
	ParmKindArray
	ParmKindAssociation
	ParmKindScale
)

const (
	ParmKindFloat ParmKind = iota<<1 + 2
	ParmKindInt
	ParmKindString
	ParmKindType
)

func ParmKindOf(v any) (kind ParmKind) {
	switch v.(type) {
	case float64:
		kind = ParmKindFloat
	case int64:
		kind = ParmKindInt
	case string:
		kind = ParmKindString
	}
	return
}

func (pk ParmKind) IsArray() bool {
	return (pk & ParmKindScale) == ParmKindArray
}

func (pk ParmKind) IsAssociation() bool {
	return (pk & ParmKindScale) == ParmKindAssociation
}

func (pk ParmKind) IsReadOnly() bool {
	return (pk & ParmKindReadOnly) == ParmKindReadOnly
}

func (pk ParmKind) Parse(tokens []string) (parm Parm, err error) {
	switch pk &^ ParmKindScale {
	case ParmKindValue:
		switch pk &^ ParmKindType {
		case ParmKindFloat:
			parm, err = NewParmValue(tokens, ParseFloatValue)
		case ParmKindInt:
			parm, err = NewParmValue(tokens, ParseIntValue)
		case ParmKindString:
			parm, err = NewParmValue(tokens, CloneString)
		}
	case ParmKindArray:
		switch pk &^ ParmKindType {
		case ParmKindFloat:
			parm, err = NewParmArray(tokens, ParseFloatValue)
		case ParmKindInt:
			parm, err = NewParmArray(tokens, ParseIntValue)
		case ParmKindString:
			parm, err = NewParmArray(tokens, CloneString)
		}
	case ParmKindAssociation:
		switch pk &^ ParmKindType {
		case ParmKindFloat:
			parm, err = NewParmAssociation(tokens, ParseFloatValue)
		case ParmKindInt:
			parm, err = NewParmAssociation(tokens, ParseIntValue)
		case ParmKindString:
			parm, err = NewParmAssociation(tokens, CloneString)
		}
	}
	if (pk &^ ParmKindReadOnly) == ParmKindReadOnly {
		parm = ReadOnly{parm}
	}
	return
}

type ReadOnly struct{ V Parm }

func (ro ReadOnly) Kind() ParmKind {
	return ParmKindReadOnly | ro.V.Kind()
}

func (ro ReadOnly) Len() int {
	return ro.V.Len()
}

func (ro ReadOnly) String() string {
	return ro.V.String()
}

func (ro ReadOnly) Strings() []string {
	return ro.V.Strings()
}

func (ro ReadOnly) Typeset() []string {
	return append([]string{"-r"}, ro.V.Typeset()...)
}

type ParmValues interface{ float64 | int64 | string }

type ParmValue[T ParmValues] struct{ V T }

func NewParmValue[T ParmValues](
	tokens []string, f func(string) (T, error),
) (v ParmValue[T], err error) {
	if len(tokens) == 0 {
		err = xerrors.ErrIncomplete
	} else {
		v.V, err = f(tokens[0])
	}
	return
}

func (v ParmValue[T]) Add(more ParmValue[T]) ParmValue[T] {
	v.V += more.V
	return v
}

func (v ParmValue[T]) Kind() ParmKind {
	return ParmKindOf(v.V)
}

func (v ParmValue[T]) Len() int {
	return len(v.String())
}

func (v ParmValue[T]) String() string {
	return fmt.Sprint(v.V)
}

func (v ParmValue[T]) Strings() []string {
	return []string{v.String()}
}

func (v ParmValue[T]) Typeset() (flags []string) {
	kind := v.Kind()
	switch kind & ParmKindType {
	case ParmKindFloat:
		flags = append(flags, "-F")
	case ParmKindInt:
		flags = append(flags, "-i")
	}
	return
}

type ParmArray[T ParmValues] []ParmValue[T]

func CloneParmStrings(args []string) ParmArray[string] {
	ar := make(ParmArray[string], len(args))
	for i, s := range args {
		ar[i] = ParmValue[string]{strings.Clone(s)}
	}
	return ar
}

func NewParmArray[T ParmValues](
	tokens []string, f func(string) (T, error),
) (ar ParmArray[T], err error) {
	ar = make(ParmArray[T], len(tokens))
	for i, s := range tokens {
		var v T
		if v, err = f(s); err != nil {
			err = xerrors.Label(err, i)
			break
		} else {
			ar[i] = ParmValue[T]{v}
		}
	}
	return
}

func (ar ParmArray[T]) Add(more ParmArray[T]) ParmArray[T] {
	return append(ar, more...)
}

func (ParmArray[T]) Kind() ParmKind {
	var v T
	return ParmKindArray | ParmKindOf(v)
}

func (ar ParmArray[T]) Len() int {
	return len(ar)
}

func (ar ParmArray[T]) String() string {
	sb := new(strings.Builder)
	for i, v := range ar {
		if i > 0 {
			sb.WriteRune(' ')
		}
		sb.WriteString(v.String())
	}
	return sb.String()
}

func (ar ParmArray[T]) Strings() (ss []string) {
	for _, v := range ar {
		ss = append(ss, v.Strings()...)
	}
	return
}

func (ParmArray[T]) Typeset() []string {
	var v ParmValue[T]
	return append([]string{"-a"}, v.Typeset()...)
}

type ParmAssociation[T ParmValues] map[string]ParmValue[T]

func NewParmAssociation[T ParmValues](
	tokens []string, f func(string) (T, error),
) (as ParmAssociation[T], err error) {
	as = make(ParmAssociation[T])
	n := len(tokens)
	for i := 0; i < n; i += 2 {
		var v T
		k := tokens[i]
		if i == n-1 {
			err = xerrors.Incomplete(i)
			break
		}
		if v, err = f(tokens[i+1]); err != nil {
			err = xerrors.Label(err, i)
			break
		} else {
			as[k] = ParmValue[T]{v}
		}
	}
	return
}

func (as ParmAssociation[T]) Add(more ParmAssociation[T]) ParmAssociation[T] {
	maps.Copy(as, more)
	return as
}

func (ParmAssociation[T]) Kind() ParmKind {
	var v T
	return ParmKindAssociation | ParmKindOf(v)
}

func (as ParmAssociation[T]) Len() int {
	return len(as)
}

func (as ParmAssociation[T]) String() string {
	sb := new(strings.Builder)
	keys := xmaps.Keys(as)
	slices.Sort(keys)
	for _, k := range keys {
		if sb.Len() > 0 {
			sb.WriteRune(' ')
		}
		sb.WriteString(k)
		sb.WriteRune(' ')
		sb.WriteString(as[k].String())
	}
	return sb.String()
}

func (as ParmAssociation[T]) Strings() (ss []string) {
	keys := xmaps.Keys(as)
	slices.Sort(keys)
	for _, k := range keys {
		v := as[k]
		ss = append(ss, k)
		ss = append(ss, v.Strings()...)
	}
	return
}

func (ParmAssociation[T]) Typeset() []string {
	var v ParmValue[T]
	return append([]string{"-A"}, v.Typeset()...)
}

type ParmAddOrOverwrite uint8

const (
	ParmAdd ParmAddOrOverwrite = iota
	ParmOverwrite
)

type Parms map[string]Parm

var Env, Global Parms

func IsEnvParms(parms Parms) bool {
	return reflect.ValueOf(parms).Pointer() ==
		reflect.ValueOf(Env).Pointer()
}
func IsGlobalParms(parms Parms) bool {
	return reflect.ValueOf(parms).Pointer() ==
		reflect.ValueOf(Global).Pointer()
}

func GetReadOnlyValue[T ParmValues](parms Parms, k string) T {
	return parms[k].(ReadOnly).V.(ParmValue[T]).V
}

func GetReadOnlyArray[T ParmValues](parms Parms, k string) []T {
	pa := parms[k].(ReadOnly).V.(ParmArray[T])
	vs := make([]T, len(pa))
	for i, pv := range pa {
		vs[i] = pv.V
	}
	return vs
}

func SetReadOnlyValue[T ParmValues](parms Parms, k string, v T) {
	parms[k] = ReadOnly{ParmValue[T]{v}}
}

func SetReadOnlyArray[T ParmValues](parms Parms, k string, vs []T) {
	pa := make(ParmArray[T], len(vs))
	for i, v := range vs {
		pa[i] = ParmValue[T]{v}
	}
	parms[k] = ReadOnly{pa}
}

func (parms Parms) Environ() []string {
	sb := new(strings.Builder)
	keys := xmaps.Keys(parms)
	slices.Sort(keys)
	env := make([]string, len(keys))
	for i, k := range keys {
		sb.Reset()
		fmt.Fprint(sb, k, "=")
		for i, s := range parms[k].Strings() {
			if i > 0 {
				sb.WriteRune(' ')
			}
			sb.WriteString(s)
		}
		env[i] = strings.Clone(sb.String())
	}
	return env
}

func (parms Parms) Update(
	k string, tokens []string, ao ParmAddOrOverwrite,
) error {
	parm, ok := parms[k]
	if !ok {
		parms[k] = ParmValue[string]{strings.Join(tokens, " ")}
		return nil
	}
	kind := parm.Kind()
	if kind.IsReadOnly() {
		return xerrors.Label(ErrReadOnly, k)
	}
	update, err := kind.Parse(tokens)
	if err != nil {
		return xerrors.Label(err, k)
	}
	if ao == ParmAdd {
		parms[k] = parm.(ParmAdder).Add(update)
	} else {
		parms[k] = update
	}
	return nil
}

func ParseFloatValue(s string) (float64, error) {
	return strconv.ParseFloat(s, 64)
}

func ParseIntValue(s string) (int64, error) {
	return strconv.ParseInt(s, 0, 64)
}

func CloneString(s string) (string, error) {
	return strings.Clone(s), nil
}

func BackSlashEscape(s string) string {
	sb := new(strings.Builder)
	for _, r := range s {
		if r == '\\' || r == ' ' || r == '\t' {
			sb.WriteRune('\\')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}
