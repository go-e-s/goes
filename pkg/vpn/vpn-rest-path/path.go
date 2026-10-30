// Copyright © 2026 Tom Grennan. All rights reserved.
// Copyright © 2023-2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package vpn_rest_path

import (
	"fmt"
	"runtime"
	"strings"
	"sync"

	"github.com/platinasystems/goes/v2/pkg/program"
)

const (
	Approve                 = "/approve"
	Certify                 = "/certify"
	Checkin                 = "/checkin"
	CheckinExchange         = "/checkin/exchange"
	CheckinGuest            = "/checkin/guest"
	Deny                    = "/deny"
	DnsQuery                = "/dns-query"
	Dump                    = "/dump"
	DumpSubscribers         = "/dump/subscribers"
	Invite                  = "/invite"
	Reload                  = "/reload"
	Revise                  = "/revise"
	ReviseIds               = "/revise/ids"
	Show                    = "/show"
	ShowAddress             = "/show/address"
	ShowAdmins              = "/show/admins"
	ShowDomain              = "/show/domain"
	ShowExchanges           = "/show/exchanges"
	ShowPending             = "/show/pending"
	ShowPrefix              = "/show/prefix"
	ShowRegistryVersion     = "/show/registry/version"
	ShowStart               = "/show/start"
	ShowStatus              = "/show/status"
	ShowSubscriberAddressed = "/show/subscriber/addressed"
	ShowSubscriberId        = "/show/subscriber/id"
	ShowSubscriberNamed     = "/show/subscriber/named"
	ShowSubscribersAll      = "/show/subscribers/all"
	ShowSubscribersIn       = "/show/subscribers/in"
	ShowSubscribersMatching = "/show/subscribers/matching"
	ShowSubscribersOn       = "/show/subscribers/on"
	Subscribe               = "/subscribe"
	Unsubscribe             = "/unsubscribe"
	Whois                   = "/whois"
	WhoisAddressed          = "/whois/addressed"
	WhoisId                 = "/whois/id"
	WhoisNamed              = "/whois/named"
)

var Roots = []string{
	Approve,
	Certify,
	Checkin,
	Deny,
	DnsQuery,
	Dump,
	Invite,
	Reload,
	Revise,
	Show,
	Subscribe,
	Unsubscribe,
	Whois,
}

var MainPlatform = sync.OnceValue(func() string {
	return fmt.Sprint(program.MainPackageName(),
		"-", runtime.GOOS,
		"-", runtime.GOARCH)
})

func Append(p string, elems ...string) string {
	sb := new(strings.Builder)
	sb.WriteString(p)
	for _, elem := range elems {
		if !strings.HasPrefix(elem, "/") {
			sb.WriteRune('/')
		}
		sb.WriteString(elem)
	}
	return sb.String()
}
