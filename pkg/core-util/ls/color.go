package ls

import (
	"fmt"

	"github.com/platinasystems/goes/v2/pkg/ansi"
)

const (
	BlockDevice = iota
	CharDevice
	Dataless
	Dir
	Executable
	NamedPipe
	NoStickDir
	Regular
	Restore
	Setgid
	Setuid
	Socket
	StickyDir
	SymLink
)

var Color = []fmt.Stringer{
	BlockDevice: ansi.YellowForeground,
	CharDevice:  ansi.YellowForeground,
	Dataless:    ansi.WhiteForeground,
	Dir:         ansi.BrightBlueForeground,
	Executable:  ansi.GreenForeground,
	NamedPipe:   ansi.WhiteForeground,
	NoStickDir:  ansi.WhiteForeground,
	Regular:     ansi.WhiteForeground,
	Restore:     ansi.Reset,
	Setgid:      ansi.WhiteForeground,
	Setuid:      ansi.WhiteForeground,
	Socket:      ansi.WhiteForeground,
	StickyDir:   ansi.WhiteForeground,
	SymLink:     ansi.CyanForeground,
}

type stub struct{}

func (stub) String() string { return "" }

func NoColor() {
	var stub stub
	for i, _ := range Color {
		Color[i] = stub
	}
}

func (pi *PathInfo) Color() string {
	c := Color[Regular]
	switch {
	case pi.IsBlockDevice():
		c = Color[BlockDevice]
	case pi.IsCharDevice():
		c = Color[CharDevice]
	case pi.IsNamedPipe():
		c = Color[NamedPipe]
	case pi.IsSocket():
		c = Color[Socket]
	case pi.IsDir():
		if pi.NoWriteOther() {
			c = Color[Dir]
		} else if pi.IsSticky() {
			c = Color[StickyDir]
		} else {
			c = Color[NoStickDir]
		}
	case pi.HasSetgid():
		c = Color[Setgid]
	case pi.HasSetuid():
		c = Color[Setuid]
	case pi.IsExecutable():
		c = Color[Executable]
	case pi.IsSymLink():
		c = Color[SymLink]
	}
	return c.String()
}
