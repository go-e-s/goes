// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package id

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"strconv"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

func Feature(ctx context.Context, args []string) error {
	var u *user.User
	var gname, euname, egname string
	var groups []*user.Group
	var flags struct {
		A     bool `flag:"A" usage:"Print user process audit.".`
		G     bool `flag:"G" usage:"Print group IDs."`
		M     bool `flag:"M" usage:"Print process MAC label."`
		P     bool `flag:"P" usage:"Print password file entry."`
		Login bool `flag:"c" usage:"Print login class."`
		EGID  bool `flag:"g" usage:"Print effective group ID."`
		GName bool `flag:"n" usage:"Print user or group name instead of number."`
		Human bool `flag:"p" usage:"Print human readable output."`
		RUID  bool `flag:"r" usage:"Print real user ID."`
		EUID  bool `flag:"u" usage:"Print effective user ID."`
	}

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&flags)
	flagset.Label = "ID"
	err := flagset.Parse(args[1:], `
usage: ID [-flags] [user]
Print “user” (or current user's) identity.

`, flagset)
	if err != nil {
		return err
	}

	args = flagset.Args()

	uid := os.Getuid()
	gid := os.Getgid()
	sgid := fmt.Sprint(gid)
	if group, err := user.LookupGroupId(sgid); err == nil {
		gname = GroupNameOrId(group)
	} else if gid == 0 {
		gname = "wheel"
	} else {
		gname = sgid
	}

	if len(args) == 0 {
		if u, err = user.Current(); err != nil {
			u = &user.User{
				Uid: fmt.Sprint(uid),
				Gid: fmt.Sprint(gid),
			}
			if uid == 0 {
				u.Username = "root"
			} else {
				u.Username = fmt.Sprint(uid)
			}
			if gids, err := os.Getgroups(); err != nil {
				return err
			} else {
				groups = make([]*user.Group, len(gids))
				for i, gid := range gids {
					groups[i] = &user.Group{
						Gid: fmt.Sprint(gid),
					}
				}
			}
		}
	} else {
		if _, err = strconv.ParseUint(args[0], 32, 10); err == nil {
			u, err = user.LookupId(args[0])
		} else {
			u, err = user.Lookup(args[0])
		}
		if err != nil {
			return err
		}
	}
	if groups == nil {
		if sgids, err := u.GroupIds(); err != nil {
			return err
		} else {
			groups = make([]*user.Group, len(sgids))
			for i, sgid := range sgids {
				groups[i], err = user.LookupGroupId(sgid)
				if err != nil {
					return err
				}
			}
		}
	}

	euid, egid := os.Geteuid(), os.Getegid()
	seuid, segid := fmt.Sprint(euid), fmt.Sprint(egid)

	if eu, err := user.LookupId(seuid); err != nil {
		euname = seuid
	} else {
		euname = eu.Username
	}
	if eg, err := user.LookupGroupId(segid); err != nil {
		egname = segid
	} else {
		egname = eg.Name
	}

	switch {
	case flags.A:
		return xerrors.FIXME()
	case flags.Login:
		return xerrors.FIXME()
	case flags.EGID:
		var s string
		if len(args) == 0 && !flags.RUID {
			if flags.GName {
				s = egname
			} else {
				s = segid
			}
		} else if flags.GName {
			s = gname
		} else {
			s = u.Gid
		}
		fmt.Println(s)
	case flags.EUID:
		var s string
		if len(args) == 0 && !flags.RUID {
			if flags.GName {
				s = euname
			} else {
				s = seuid
			}
		} else if flags.GName {
			s = u.Username
		} else {
			s = u.Uid
		}
		fmt.Println(s)
	case flags.EGID:
		for i, group := range groups {
			if i > 0 {
				fmt.Print(" ")
			}
			fmt.Print(GroupNameOrId(group))
		}
		fmt.Println()
	case flags.M:
		return xerrors.FIXME()
	case flags.P:
		shell := os.Getenv("SHELL")
		if len(shell) == 0 || len(args) > 0 {
			shell = "SHELL"
		}
		fmt.Print(u.Username,
			":*",
			":", u.Uid,
			":", u.Gid,
			"::0:0",
			":", u.Name,
			":", u.HomeDir,
			":", shell,
			"\n")
	case flags.Human:
		fmt.Print("uid\t", u.Username, "\n")
		if len(args) == 0 {
			if seuid != u.Uid {
				fmt.Print("euid\t", seuid, "\n")
			}
			if segid != u.Gid {
				fmt.Print("egid\t", segid, "\n")
			}
		}
		if len(groups) != 0 {
			fmt.Printf("groups\t%")
			for i, group := range groups {
				if i > 0 {
					fmt.Print(" ")
				}
				fmt.Print(GroupNameOrId(group))
			}
		}
		fmt.Println()
	default:
		fmt.Printf("uid=%s(%s)", u.Uid, u.Username)
		fmt.Printf(" gid=%s(%s)", u.Gid, gname)
		if len(groups) != 0 {
			fmt.Printf(" groups=")
			for i, group := range groups {
				if i > 0 {
					fmt.Print(",")
				}
				fmt.Printf("%s(%s)", group.Gid,
					GroupNameOrId(group))
			}
		}
		fmt.Println()
	}
	return ctx.Err()
}

func GroupNameOrId(g *user.Group) string {
	s := g.Name
	if len(s) == 0 {
		if g.Gid == "0" {
			s = "wheel"
		} else {
			s = g.Gid
		}
	}
	return s
}
