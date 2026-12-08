// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2022-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

//go:build unix

package main

import (
	"embed"

	"github.com/platinasystems/goes/v2/pkg/bind/dig"
	"github.com/platinasystems/goes/v2/pkg/bind/host"
	"github.com/platinasystems/goes/v2/pkg/bind/named"
	"github.com/platinasystems/goes/v2/pkg/bind/ncz"
	"github.com/platinasystems/goes/v2/pkg/bind/nslookup"
	"github.com/platinasystems/goes/v2/pkg/core-util/cat"
	"github.com/platinasystems/goes/v2/pkg/core-util/chmod"
	"github.com/platinasystems/goes/v2/pkg/core-util/cp"
	"github.com/platinasystems/goes/v2/pkg/core-util/date"
	"github.com/platinasystems/goes/v2/pkg/core-util/echo"
	"github.com/platinasystems/goes/v2/pkg/core-util/env"
	"github.com/platinasystems/goes/v2/pkg/core-util/hostname"
	"github.com/platinasystems/goes/v2/pkg/core-util/id"
	"github.com/platinasystems/goes/v2/pkg/core-util/kill"
	"github.com/platinasystems/goes/v2/pkg/core-util/ln"
	"github.com/platinasystems/goes/v2/pkg/core-util/ls"
	"github.com/platinasystems/goes/v2/pkg/core-util/mkdir"
	"github.com/platinasystems/goes/v2/pkg/core-util/mknod"
	"github.com/platinasystems/goes/v2/pkg/core-util/pwd"
	"github.com/platinasystems/goes/v2/pkg/core-util/rm"
	"github.com/platinasystems/goes/v2/pkg/core-util/sleep"
	"github.com/platinasystems/goes/v2/pkg/core-util/stty"
	"github.com/platinasystems/goes/v2/pkg/core-util/sync"
	"github.com/platinasystems/goes/v2/pkg/fhs"
	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/log"
	icmp_ping "github.com/platinasystems/goes/v2/pkg/net-tool/icmp-ping"
	"github.com/platinasystems/goes/v2/pkg/net-tool/ifconfig"
	"github.com/platinasystems/goes/v2/pkg/net-tool/im"
	"github.com/platinasystems/goes/v2/pkg/net-tool/ndp"
	"github.com/platinasystems/goes/v2/pkg/net-tool/netcat"
	"github.com/platinasystems/goes/v2/pkg/net-tool/netstat"
	"github.com/platinasystems/goes/v2/pkg/net-tool/route"
	udp_echo "github.com/platinasystems/goes/v2/pkg/net-tool/udp-echo"
	udp_ping "github.com/platinasystems/goes/v2/pkg/net-tool/udp-ping"
	"github.com/platinasystems/goes/v2/pkg/net-tool/wget"
	www_echo "github.com/platinasystems/goes/v2/pkg/net-tool/www-echo"
	www_ping "github.com/platinasystems/goes/v2/pkg/net-tool/www-ping"
	"github.com/platinasystems/goes/v2/pkg/program"
	"github.com/platinasystems/goes/v2/pkg/shell"
	"github.com/platinasystems/goes/v2/pkg/show"
	show_daemons "github.com/platinasystems/goes/v2/pkg/show-daemons"
	show_pem "github.com/platinasystems/goes/v2/pkg/show-pem"
	show_systemd "github.com/platinasystems/goes/v2/pkg/show-systemd"
	"github.com/platinasystems/goes/v2/pkg/standby"
	"github.com/platinasystems/goes/v2/pkg/system"
	vpn_exchange "github.com/platinasystems/goes/v2/pkg/vpn/vpn-exchange"
	vpn_guest "github.com/platinasystems/goes/v2/pkg/vpn/vpn-guest"
	vpn_init "github.com/platinasystems/goes/v2/pkg/vpn/vpn-init"
	vpn_registry "github.com/platinasystems/goes/v2/pkg/vpn/vpn-registry"
	vpn_rest_admin "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-admin"
	vpn_rest_show "github.com/platinasystems/goes/v2/pkg/vpn/vpn-rest-show"
	"github.com/platinasystems/goes/v2/pkg/xdg"
	"github.com/platinasystems/goes/v2/pkg/xos"
	"github.com/platinasystems/goes/v2/pkg/xpiv"
)

//go:embed completion.* LICENSE PATENTS
var content embed.FS
var showcontent = show.FS{content}.Feature

var feature = goes.Features{
	"cat":      cat.Feature,
	"chmod":    chmod.Feature,
	"cp":       cp.Feature,
	"date":     date.Feature,
	"debug":    log.Feature,
	"dig":      dig.Feature,
	"echo":     echo.Feature,
	"env":      env.Feature,
	"errata":   log.Feature,
	"fault":    log.Feature,
	"host":     host.Feature,
	"hostname": hostname.Feature,
	"id":       id.Feature,
	"ifconfig": ifconfig.Feature,
	"im":       im.Feature,
	"info":     log.Feature,
	"kill":     kill.Feature,
	"ln":       ln.Feature,
	"ls":       ls.Feature,
	"mkdir":    mkdir.Feature,
	"mknod":    mknod.Feature,
	"named":    named.Feature,

	"named-checkzone": ncz.Feature,

	"nc":       netcat.Feature,
	"ndp":      ndp.Feature,
	"netcat":   netcat.Feature,
	"netstat":  netstat.Feature,
	"notice":   log.Feature,
	"nslookup": nslookup.Feature,
	"ping":     icmp_ping.Feature,
	"pwd":      pwd.Feature,
	"rm":       rm.Feature,
	"route":    route.Feature,
	"sh":       shell.Feature,
	"show": goes.Features{
		"completion.bash": showcontent,
		"completion.zsh":  showcontent,
		"daemons":         show_daemons.Feature,
		"fhs": goes.Features{
			"cache": show.Result[string]{fhs.Cache}.Feature,
			"config": show.Result[string]{func() string {
				return fhs.Config(program.Path())
			}}.Feature,
			"data": show.Result[string]{func() string {
				return fhs.Data(program.Path())
			}}.Feature,
			"run": show.Result[string]{fhs.RunTime}.Feature,
			"state": show.Result[string]{func() string {
				return fhs.State(program.Path())
			}}.Feature,
		}.Select,
		"LICENSE": showcontent,
		"PATENTS": showcontent,
		"program": goes.Features{
			"build-info": show.QualifiedResult[string]{
				program.BuildInfoString,
			}.Feature,
			"cache-dir": show.Reference[string]{
				&goes.Dir.Cache,
			}.Feature,
			"config-dir": show.Reference[string]{
				&goes.Dir.Config,
			}.Feature,
			"data-dir": show.Reference[string]{
				&goes.Dir.Data,
			}.Feature,
			"path": show.Result[string]{
				program.Path,
			}.Feature,
			"reference": show.QualifiedResult[string]{
				program.MainReference,
			}.Feature,
			"run-dir": show.Reference[string]{
				&goes.Dir.Run,
			}.Feature,
			"state-dir": show.Reference[string]{
				&goes.Dir.State,
			}.Feature,
			"version": show.QualifiedResult[string]{
				program.MainVersion,
			}.Feature,
		}.Select,
		"pem":     show_pem.Feature,
		"piv":     xpiv.Show,
		"systemd": show_systemd.Feature,
		"uptime": show.QualifiedResult[string]{
			xos.Uptime,
		}.Feature,
		"vpn": vpn_rest_show.Features.Select,
		"xdg": goes.Features{
			"cache":  show.Result[string]{xdg.CacheHome}.Feature,
			"config": show.Result[string]{xdg.ConfigHome}.Feature,
			"data":   show.Result[string]{xdg.DataHome}.Feature,
			"run":    show.Result[string]{xdg.RunTimeDir}.Feature,
			"state":  show.Result[string]{xdg.StateHome}.Feature,
		}.Select,
	}.Select,
	"sleep":   sleep.Feature,
	"standby": standby.Feature,
	"stty":    stty.Feature,
	"sync":    sync.Feature,
	"system":  system.Feature,
	"udp": goes.Features{
		"echo": udp_echo.Feature,
		"ping": udp_ping.Feature,
	}.Select,
	"vpn": goes.Features{
		"admin":    vpn_rest_admin.Features.Select,
		"exchange": vpn_exchange.Feature,
		"guest":    vpn_guest.Feature,
		"init":     vpn_init.Feature,
		"registry": vpn_registry.Feature,
	}.Select,
	"wget": wget.Feature,
	"www": goes.Features{
		"echo": www_echo.Feature,
		"ping": www_ping.Feature,
	}.Select,
}

func init() { shell.IsBuiltIn = feature.IsBuiltIn }
func main() { goes.Perform(feature.Select) }
