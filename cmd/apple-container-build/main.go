// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func main() {
	dryrun := flag.Bool("n", false, "Print but don't exec commands.")
	platform := flag.String("platform", "", "default linux/GOARCH")
	trace := flag.Bool("x", false, "Print before command exec.")
	flag.Usage = func() {
		prog := filepath.Base(os.Args[0])
		fmt.Fprint(flag.CommandLine.Output(),
			"usage:", prog, " [-flags] [package]\n",
			"KO-like build program combined w/ any kodata.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *dryrun {
		trace = dryrun
	}

	pkg := "."
	if flag.NArg() > 1 {
		pkg = flag.Arg(0)
	}

	goos := "linux"
	goarch, ok := os.LookupEnv("GOARCH")
	if !ok {
		goarch = runtime.GOARCH
	}
	if len(*platform) == 0 {
		s := path.Join(goos, goarch)
		platform = &s
	} else {
		goos, goarch = path.Split(*platform)
	}

	env := []string{"CGO_ENABLED=0", "GOOS=" + goos, "GOARCH=" + goarch}
	if *trace {
		tracecmd("export", env...)
	}
	env = append(env, slices.DeleteFunc(os.Environ(), envfilter)...)

	pkgdir := listdir(pkg)
	app := filepath.Base(pkgdir)
	o := strings.Join([]string{app, goos, goarch}, "-")

	args := []string{"build", "-ldflags", "-w -s", "-o", o, pkg}
	if *trace {
		tracecmd("go", args...)
	}
	if !*dryrun {
		cmd := exec.Command("go", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Env = env
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
	}

	df := new(bytes.Buffer)
	fmt.Fprint(df,
		"FROM scratch\n",
		"COPY ", o, " /ko-app/", app, "\n",
		`ENTRYPOINT ["/ko-app/`, app, `"]`, "\n")
	kodata := filepath.Join(pkgdir, "kodata")
	if fi, err := os.Stat(kodata); err == nil && fi.IsDir() {
		fmt.Fprintln(df, "COPY", kodata, "/ko-data")
	} else {
		fmt.Fprintln(df, "ADD empty_ko_data.tar /ko-data")
	}
	fmt.Fprintln(df, "ENV", `KO_DATA_PATH="/ko-data"`)

	args = []string{"build",
		"-t", app,
		"-f", "-",
		"--platform", *platform,
		"."}
	if *trace {
		tracecmd("container", args...)
	}
	if !*dryrun {
		cmd := exec.Command("container", args...)
		cmd.Stdin = df
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatal(err)
		}
	}
}

func envfilter(kv string) bool {
	return strings.HasPrefix(kv, "CGO_ENABLED") ||
		strings.HasPrefix(kv, "GOOS") ||
		strings.HasPrefix(kv, "GOARCH")
}

func listdir(pkg string) string {
	b, err := exec.Command("go", "list", "-f", "{{.Dir}}", pkg).
		CombinedOutput()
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

func tracecmd(cmd string, args ...string) {
	fmt.Print("+ ", cmd)
	for _, s := range args {
		fmt.Print(" ")
		if strings.Contains(s, " ") {
			fmt.Printf("%q", s)
		} else {
			fmt.Print(s)
		}
	}
	fmt.Println()
}
