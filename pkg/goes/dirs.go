// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package goes

import (
	"os"
	"path/filepath"

	"github.com/platinasystems/goes/v2/pkg/fhs"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/xdg"
)

const PkgSubDir = "goes"

var Dir struct {
	Cache  string `flag:"cache-dir" usage:"Non-essential, ephemeral data."`
	Config string `flag:"config-dir" usage:"Persistent configuration."`
	Data   string `flag:"data-dir" usage:"Essential, persistent data."`
	Run    string `flag:"run-dir" usage:"Non-essential, ephemeral runtime files and objects,"`
	State  string `flag:"state-dir" usage:"Non-essential, persistent data."`
}

func init() {
	if s, ok := os.LookupEnv(os.Getenv("KO_DATA_PATH")); ok {
		tmp := os.TempDir()
		Dir.Cache = tmp
		Dir.Config = s
		Dir.Data = s
		Dir.Run = tmp
		Dir.State = tmp
	} else if os.Geteuid() == 0 {
		pp := program.Path()
		Dir.Cache = filepath.Join(fhs.Cache(), PkgSubDir)
		Dir.Config = filepath.Join(fhs.Config(pp), PkgSubDir)
		Dir.Data = filepath.Join(fhs.Data(pp), PkgSubDir)
		Dir.Run = filepath.Join(fhs.RunTime(), PkgSubDir)
		Dir.State = filepath.Join(fhs.State(pp), PkgSubDir)
	} else {
		Dir.Cache = filepath.Join(xdg.CacheHome(), PkgSubDir)
		Dir.Config = filepath.Join(xdg.ConfigHome(), PkgSubDir)
		Dir.Data = filepath.Join(xdg.DataHome(), PkgSubDir)
		Dir.Run = filepath.Join(xdg.RunTimeDir(), PkgSubDir)
		Dir.State = filepath.Join(xdg.StateHome(), PkgSubDir)
	}
}
