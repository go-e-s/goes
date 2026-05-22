// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/platinasystems/goes/v2/pkg/xcontext"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
	"github.com/platinasystems/goes/v2/pkg/xstrings"
)

func Expand(ctx context.Context, parms Parms, s string, qc rune) (
	args []string, err error,
) {
	var q, name string
	var x []string
	sb := new(strings.Builder)
	join_sb_to_x0 := func() {
		if len(x) > 0 {
			if sb.Len() > 0 {
				sb.WriteString(x[0])
				x[0] = strings.Clone(sb.String())
				sb.Reset()
			}
		}
	}
	append_x_to_args := func() {
		args = append(args, x...)
		x = x[:0]
	}
	append_recursion_to_last_x := func() {
		var recursion []string
		if len(s) == 0 || len(x) == 0 {
			return
		}
		r, _ := utf8.DecodeRuneInString(s)
		if unicode.IsSpace(r) {
			return
		}
		recursion, err = Expand(ctx, parms, s, 0)
		if err == nil && len(recursion) > 0 {
			nx := len(x)
			x[nx-1] += recursion[0]
			x = append(x, recursion[1:]...)
		}
		s = ""
	}
	for err == nil && len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		switch r {
		case utf8.RuneError:
			err = ErrInvalidUnicode
		case '\\':
			r, _, s, err = strconv.UnquoteChar(s, 0)
			if err == nil {
				sb.WriteRune(r)
			}
		case '\'':
			q, s = unquote(s)
			sb.WriteString(q)
		case '"':
			q, s = unquote(s)
			if x, err = Expand(ctx, parms, q, r); err == nil {
				for i, xs := range x {
					if i > 0 {
						sb.WriteRune(' ')
					}
					sb.WriteString(xs)
				}
			}
		case '`':
			q, s = unquote(s)
			if x, err = expandCommand(ctx, parms, q); err == nil {
				join_sb_to_x0()
				append_x_to_args()
			}
		case '$':
			s = xstrings.Skip(s, n)
			if len(s) == 0 {
				sb.WriteRune('$')
				continue
			}
			r, n = utf8.DecodeRuneInString(s)
			switch r {
			case utf8.RuneError:
				s = s[:0]
				err = ErrInvalidUnicode
			case '$':
				s = xstrings.Skip(s, n)
				x = Global[s[:n]].Strings()
			case '\'':
				s = xstrings.Skip(s, n)
				x, s, err = expandDollarSingleQuote(s)
			case '0', '?', '@':
				x = parms[s[:n]].Strings()
				s = xstrings.Skip(s, n)
			case '*':
				s = xstrings.Skip(s, n)
				x = parms["@"].Strings()
				if len(x) > 0 && qc == '"' {
					x = []string{strings.Join(x, " ")}
				}
			case '{':
				q, s = unwrap(s, '{', '}')
				x, err = expandParm(ctx, parms, q)
			case '(':
				q, s = unwrap(s, '(', ')')
				x, err = expandCommand(ctx, parms, q)
			default:
				if name, s = ParmPosition(s); len(name) > 0 {
					x, err = positional(parms, name)
				} else if name, s = ParmName(s); len(name) == 0 {
					err = xerrors.Invalid(s)
				} else if parm, ok := parms[name]; ok {
					x = parm.Strings()
				} else if parm, ok = Global[name]; ok {
					x = parm.Strings()
				} else if parm, ok := Env[name]; ok {
					x = parm.Strings()
				} else {
					err = xerrors.NotFound(name)
				}
			}
			if err == nil {
				join_sb_to_x0()
				append_recursion_to_last_x()
				append_x_to_args()
			}
		default:
			sb.WriteRune(r)
			s = xstrings.Skip(s, n)
		}
	}
	if sb.Len() > 0 {
		args = append(args, sb.String())
	}
	return
}

func expandCommand(ctx context.Context, parms Parms, s string) (
	[]string, error,
) {
	var wg sync.WaitGroup
	var outbytes, errbytes []byte
	id := "command-substitution"
	devnull, err := os.Open("/dev/null")
	if err != nil {
		return nil, err
	}
	p1r, p1w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	p2r, p2w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	input := NewInputScript(id, strings.NewReader(s))
	ctx = xcontext.WithAlt(ctx, &os.Stdin, devnull)
	ctx = xcontext.WithAlt(ctx, &os.Stdout, p1w)
	ctx = xcontext.WithAlt(ctx, &os.Stderr, p2w)
	wg.Go(func() {
		outbytes, _ = io.ReadAll(p1r)
	})
	wg.Go(func() {
		errbytes, _ = io.ReadAll(p2r)
	})
	err = Shell(ctx, input)
	p1w.Close()
	p2w.Close()
	wg.Wait()
	if len(errbytes) > 0 {
		trim := string(bytes.TrimSpace(errbytes))
		if err == nil {
			err = errors.New(trim)
		} else {
			err = fmt.Errorf("%w: %s", err, trim)
		}
	}
	trim := string(bytes.TrimSpace(outbytes))
	return strings.Fields(trim), err
}

func expandDollarSingleQuote(s string) (x []string, ś string, err error) {
	i := xstrings.UnescapedRuneIndex(s, '\'')
	if i < 1 {
		err = xerrors.Incomplete("<$'>")
		return
	}
	ś = s[i+1:]
	s = s[:i]
	sb := new(strings.Builder)
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError {
			err = xerrors.Invalid("rune")
			break
		}
		if r != '\\' {
			s = xstrings.Skip(s, n)
		} else if r, _, s, err = strconv.UnquoteChar(s, 0); err != nil {
			break
		} else if r == utf8.RuneError {
			err = xerrors.Invalid("quoted rune")
			break
		}
		sb.WriteRune(r)
	}
	if sb.Len() > 0 {
		x = []string{sb.String()}
	}
	return
}

func expandParm(ctx context.Context, parms Parms, s string) ([]string, error) {
	hasHashPrefix := strings.HasPrefix(s, "#")
	if hasHashPrefix {
		s = strings.TrimPrefix(s, "#")
	}
	k, s := ParmName(s)
	if len(k) == 0 {
		return nil, nil
	}
	parm, ok := parms[k]
	if !ok && !IsGlobalParms(parms) {
		parm, ok = Global[k]
	}
	if !ok {
		parm, ok = Env[k]
	}
	if ok && hasHashPrefix {
		return []string{fmt.Sprint(parm.Len())}, nil
	}
	switch {
	case strings.HasPrefix(s, ":-"):
		s = strings.TrimPrefix(s, ":-")
		if ok && parm.Len() > 0 {
			return parm.Strings(), nil
		}
		return Expand(ctx, parms, s, 0)
	case strings.HasPrefix(s, "-"):
		s = strings.TrimPrefix(s, "-")
		if ok {
			if parm.Len() > 0 {
				return parm.Strings(), nil
			}
			return nil, nil
		}
		return Expand(ctx, parms, s, 0)
	case strings.HasPrefix(s, ":="):
		s = strings.TrimPrefix(s, ":=")
		if ok {
			if parm.Len() > 0 {
				return parm.Strings(), nil
			}
		}
		x, err := Expand(ctx, parms, s, 0)
		if err == nil {
			err = Global.Update(k, x, ParmOverwrite)
		}
		return x, err
	case strings.HasPrefix(s, "="):
		s = strings.TrimPrefix(s, "=")
		if ok {
			if parm.Len() > 0 {
				return parm.Strings(), nil
			}
			return nil, nil
		}
		x, err := Expand(ctx, parms, s, 0)
		if err == nil {
			err = Global.Update(k, x, ParmOverwrite)
		}
		return x, err
	case strings.HasPrefix(s, ":?"):
		s = strings.TrimPrefix(s, ":?")
		if ok {
			if parm.Len() > 0 {
				return parm.Strings(), nil
			}
			return nil, xerrors.Invalid(k)
		}
		return nil, xerrors.NotFound(k)
	case strings.HasPrefix(s, "?"):
		s = strings.TrimPrefix(s, "?")
		if ok {
			if parm.Len() > 0 {
				return parm.Strings(), nil
			}
			return nil, nil
		}
		return nil, xerrors.NotFound(k)
	case strings.HasPrefix(s, ":+"):
		s = strings.TrimPrefix(s, ":+")
		if ok && parm.Len() > 0 {
			return Expand(ctx, parms, s, 0)
		}
		return nil, nil
	case strings.HasPrefix(s, "+"):
		s = strings.TrimPrefix(s, "+")
		if ok {
			return Expand(ctx, parms, s, 0)
		}
		return nil, nil
	case strings.HasPrefix(s, "##"):
		s = strings.TrimPrefix(s, "##")
		return removeLongestPrefix(parm.String(), s)
	case strings.HasPrefix(s, "%%"):
		s = strings.TrimPrefix(s, "%%")
		return removeLongestSuffix(parm.String(), s)
	case strings.HasPrefix(s, "#"):
		s = strings.TrimPrefix(s, "#")
		return removeShortestPrefix(parm.String(), s)
	case strings.HasPrefix(s, "%"):
		s = strings.TrimPrefix(s, "%")
		return removeShortestSuffix(parm.String(), s)
	}
	if ok {
		return parm.Strings(), nil
	}
	return nil, nil
}

func positional(parms Parms, s string) ([]string, error) {
	if s == "0" {
		if parm, ok := parms[s]; ok {
			return parm.Strings(), nil
		}
		return nil, xerrors.NotFound(s)
	}
	i64, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return nil, err
	}
	i := int(i64) - 1
	args := GetReadOnlyArray[string](parms, "@")
	if i < len(args) {
		return nil, xerrors.Range(s)
	}
	return args[i : i+1], nil
}

func removeLongestPrefix(s, pat string) ([]string, error) {
	return nil, xerrors.Unsupported("##")
}

func removeLongestSuffix(s, pat string) ([]string, error) {
	return nil, xerrors.Unsupported("%%")
}

func removeShortestPrefix(s, pat string) ([]string, error) {
	return nil, xerrors.Unsupported("#")
}

func removeShortestSuffix(s, pat string) ([]string, error) {
	return nil, xerrors.Unsupported("%")
}

// Return string between single, double, or back quotes along w/ remainder.
func unquote(s string) (string, string) {
	q, n := utf8.DecodeRuneInString(s)
	if q == utf8.RuneError {
		return "", ""
	}
	s = xstrings.Skip(s, n)
	i := xstrings.UnescapedRuneIndex(s, q)
	if i < 0 {
		return "", ""
	}
	return s[:i], s[i+n:]
}

// Return string between matching open and closed runes along w/ remainder.
func unwrap(s string, o, c rune) (enclosed, remainder string) {
	var escaped bool
	var n int
	lo := utf8.RuneLen(o)
	lc := utf8.RuneLen(c)
	if lo <= 0 || lc <= 0 {
		remainder = s
		return
	}
	for i, r := range s {
		if escaped {
			escaped = false
		} else if r == '\\' {
			escaped = true
		} else if r == o {
			n += 1
		} else if r == c {
			n -= 1
			if n <= 0 {
				enclosed = s[lo:i]
				remainder = s[i+lc:]
				break
			}
		}
	}
	return
}
