// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package ipc

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/rpc"
	"os"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

type Connecter interface {
	Connect(context.Context, string) (net.Conn, error)
}

type Request struct {
	Connecter
	In string `flag:"in" usage:"Input FILE or '-' for STDIN."`
}

func (req *Request) Func(ctx context.Context, args []string) error {
	flagset := goes.NewFlagSet("ioc")
	flagset.Struct(req)
	flagset.Label = "IPC"
	err := flagset.Parse(args[1:], `
usage: IPC [-flags] <host> <command> [<args>]
Run command on <host>.`, "\n\n", flagset)
	if err != nil {
		return err
	}
	args = flagset.Args()
	if len(args) == 0 {
		return xerrors.Incomplete("host")
	}
	host := args[0]
	if args = args[1:]; len(args) == 0 {
		return xerrors.Incomplete("command")
	}
	if len(req.In) > 0 {
		var b []byte
		if req.In == "-" {
			b, err = io.ReadAll(os.Stdin)
		} else {
			b, err = os.ReadFile(req.In)
		}
		if err != nil {
			return err
		}
		args = append([]string{"-i", string(b)}, args...)
	}

	conn, err := req.Connect(ctx, host)
	if err != nil {
		return err
	}

	var res string
	cl := rpc.NewClient(conn)
	call := cl.Go("Service.Select", args, &res, nil)
	select {
	case <-call.Done:
		err = call.Error
		cl.Close()
	case <-ctx.Done():
		err = ctx.Err()
		cl.Close()
		<-call.Done
	}

	if len(res) > 0 {
		fmt.Print(res)
	}
	return err
}
