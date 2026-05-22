package main

import (
	"fmt"
	"slices"

	"github.com/platinasystems/goes/v2/pkg/shell"
	"github.com/platinasystems/goes/v2/pkg/xmaps"
	"github.com/platinasystems/goes/v2/pkg/xtext"
)

func main() {
	keys := xmaps.Keys(shell.BuiltIns)
	slices.Sort(keys)
	fmt.Print(xtext.TopDownLeftRight{xtext.PageSize{80, 24}, keys})
}
