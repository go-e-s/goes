package main

import (
	"fmt"
	"slices"

	"github.com/go-e-s/goes/v3/pkg/shell"
	"github.com/go-e-s/goes/v3/pkg/xmaps"
	"github.com/go-e-s/goes/v3/pkg/xtext"
)

func main() {
	keys := xmaps.Keys(shell.BuiltIns)
	slices.Sort(keys)
	fmt.Print(xtext.TopDownLeftRight{xtext.PageSize{80, 24}, keys})
}
