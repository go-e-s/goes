// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Run [github.com/google/ko] with this environment:
//   - SOURCE_DATE_EPOCH=$(date +%s)
//   - KO_DATA_DATE_EPOCH=$(git log -1 --format=%ct)
//   - KOCACHE=$XDG_CACHE_HOME/ko
package main

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/xdg"
)

func main() {
	gitepoch := xo("git", "log", "-1", "--format=%ct")
	srcepoch := gitepoch
	status := xo("git", "status", "--porcelain")
	if len(status) != 0 {
		srcepoch = strconv.FormatInt(time.Now().Unix(), 10)
	}
	env := []string{
		"SOURCE_DATE_EPOCH=" + srcepoch,
		"KO_DATA_DATE_EPOCH=" + gitepoch,
		"KOCACHE=" + filepath.Join(xdg.CacheHome(), "ko"),
	}
	env = append(env, slices.DeleteFunc(os.Environ(), envfilter)...)
	cmd := exec.Command("ko", os.Args[1:]...)
	cmd.Env = env
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatal(err)
	}
}

func envfilter(kv string) bool {
	return strings.HasPrefix(kv, "SOURCE_DATE_EPOCH") ||
		strings.HasPrefix(kv, "KO_DATA_DATE_EPOCH") ||
		strings.HasPrefix(kv, "KOCACHE")
}

func xo(name string, args ...string) string {
	b, err := exec.Command(name, args...).CombinedOutput()
	b = bytes.TrimSpace(b)
	if err != nil {
		if len(b) > 0 {
			log.Fatalf("%s\n%w\n", b, err)
		} else {
			log.Fatal(err)
		}
	}
	return string(b)
}
