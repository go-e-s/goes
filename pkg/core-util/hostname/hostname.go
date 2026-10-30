// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package hostname

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/platinasystems/goes/v2/pkg/goes"
)

func Feature(ctx context.Context, args []string) error {
	flags := struct {
		DomainOnly bool `flag:"d" usage:"Only print domain name."`
		FQDN       bool `flag:"f" usage:"Print fully qualified domain name."`
		HostOnly   bool `flag:"s" usage:"Print name w/o domain."`
	}{
		FQDN: true,
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "HOSTNAME"
	err := flagset.Parse(args[1:], `
usage: HOSTNAME [-flags] [name]
Set or print system host name.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()
	if len(args) > 0 {
		return Sethostname(args[0])
	}

	hn, err := os.Hostname()
	if err != nil {
		return err
	}
	if dot := strings.Index(hn, "."); dot > 0 {
		if flags.DomainOnly {
			hn = hn[dot+1:]
		} else if flags.HostOnly {
			hn = hn[:dot]
		}
	}
	fmt.Println(ctx, hn)
	return nil
}
