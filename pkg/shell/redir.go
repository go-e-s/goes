// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package shell

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const RedirPattern = `^(\d*)(<&|<>|<|>&|>>\||>>|>\||>)([^)]*)$`

const (
	indexRedirAll = iota
	indexRedirFD
	indexRedirOp
	indexRedirWord
	sizeRedir
)

var RedirRegexp = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(RedirPattern)
})

type Redir []string

func MatchRedir(s string) (rd Redir, ok bool) {
	rd = Redir(RedirRegexp().FindStringSubmatch(s))
	ok = len(rd) == sizeRedir && len(rd.Op()) > 0 && len(rd.Word()) > 0
	return
}

func (rd Redir) indexed(i int) (s string) {
	if i < len(rd) {
		s = rd[i]
	}
	return
}

func (rd Redir) IsAppend() bool {
	return strings.HasPrefix(rd.Op(), ">>")
}

func (rd Redir) IsClose() bool {
	return strings.HasSuffix(rd.Op(), "&") && rd.Word() == "-"
}

func (rd Redir) IsDup() bool {
	return strings.HasSuffix(rd.Op(), "&") && rd.Word() != "-"
}

func (rd Redir) IsRead() bool {
	return strings.Contains(rd.Op(), "<")
}

func (rd Redir) IsReadWrite() bool {
	return rd.Op() == "<>"
}

func (rd Redir) IsWrite() bool {
	return strings.Contains(rd.Op(), ">")
}

func (rd Redir) MayClobber() bool {
	return strings.Contains(rd.Op(), "|")
}

func (rd Redir) ObjectFD() (int, error) {
	var fd int64
	var err error
	if s := rd.Word(); len(s) == 0 {
		if strings.Contains(rd.Op(), ">") {
			fd = 1
		}
	} else if fd, err = strconv.ParseInt(s, 10, 32); err != nil {
		fd = -1
	}
	return int(fd), err
}

func (rd Redir) Op() string {
	return rd.indexed(indexRedirOp)
}

func (rd Redir) String() (s string) {
	if len(rd) == sizeRedir {
		sub, _ := rd.SubjectFD()
		if rd.IsDup() {
			obj, _ := rd.ObjectFD()
			s = fmt.Sprint(sub, rd.Op(), obj)
		} else {
			s = fmt.Sprint(sub, rd.Op(), rd.Word())
		}
	}
	return s
}

func (rd Redir) SubjectFD() (int, error) {
	var fd int64
	var err error
	if s := rd.indexed(indexRedirFD); len(s) == 0 {
		if !strings.Contains(rd.Op(), "<") {
			fd = 1
		}
	} else if fd, err = strconv.ParseInt(s, 10, 32); err != nil {
		fd = -1
	}
	return int(fd), err
}

func (rd Redir) Word() string {
	word := rd.indexed(indexRedirWord)
	if len(word) == 0 {
		switch rd.Op() {
		case "<&":
			word = "0"
		case ">&":
			word = "1"
		}
	}
	return word
}
