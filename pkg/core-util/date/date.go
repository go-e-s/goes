// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

package date

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/platinasystems/goes/v2/pkg/goes"
	"github.com/platinasystems/goes/v2/pkg/xerrors"
)

var Flags struct {
	Date    string `flag:"d" usage:"Display described time instead of now."`
	ISO8601 string `flag:"I" usage:"Print in given ISO 8601 resolution."`
	RFC5322 bool   `flag:"R" usage:"Print in given RFC 5322 format."`
	RFC3339 string `flag:"rfc-3339" usage:"Print in RFC 3339 resolution."`
	Set     string `flag:"s" usage:"Set time described by given string."`
	UTC     bool   `flag:"u" usage:"Print or set Coordinated Universal Time (UTC)."`
}

func Feature(ctx context.Context, args []string) error {
	var layout string
	var t time.Time

	flagset := goes.NewFlagSet(args[0])
	flagset.Struct(&Flags)
	flagset.Label = "FILE"
	err := flagset.Parse(args[1:], `
usage: DATE
usage: DATE [-flags] [+FORMAT]
  or:  DATE [-u|--utc|--universal] [MMDDhhmm[[CC]YY][.ss]]
Print or set date/time.`, "\n\n", flagset, `
ISO-8601 and RFC-5322 resolutions:
	date, hours, minutes, seconds, ms, us, or ns
`)
	if err != nil {
		return err
	}

	if args = flagset.Args(); len(args) != 0 {
		if strings.HasPrefix(args[0], "+") {
			layout = strings.TrimPrefix(args[0], "+")
		} else {
			Flags.Set = args[0]
		}
	}

	if len(Flags.Set) != 0 {
		if t, err := parse(Flags.Set); err == nil {
			if Flags.UTC {
				t = t.UTC()
			}
			err = set(t)
		}
		return err
	}

	if len(layout) == 0 {
		if Flags.RFC5322 {
			layout = "02 Jan 06 15:04 -0700"
		} else if len(Flags.ISO8601) != 0 {
			switch Flags.ISO8601 {
			case "date":
				layout = "2006-01-02"
			case "hours":
				layout = "2006-01-02T15Z07:00"
			case "minutes":
				layout = "2006-01-02T15:04Z07:00"
			case "seconds":
				layout = "2006-01-02T15:04:05Z07:00"
			case "ms":
				layout = "2006-01-02T15:04:05.99Z07:00"
			case "us":
				layout = "2006-01-02T15:04:05.9999Z07:00"
			case "ns":
				layout = "2006-01-02T15:04:05.999999Z07:00"
			default:
				return xerrors.Invalid(Flags.ISO8601)
			}
		} else if len(Flags.RFC3339) != 0 {
			switch Flags.RFC3339 {
			case "date":
				layout = "2006-01-02"
			case "hours":
				layout = "2006-01-02 15Z07:00"
			case "minutes":
				layout = "2006-01-02 15:04Z07:00"
			case "seconds":
				layout = "2006-01-02 15:04:05Z07:00"
			case "ms":
				layout = "2006-01-02 15:04:05.99Z07:00"
			case "us":
				layout = "2006-01-02 15:04:05.9999Z07:00"
			case "ns":
				layout = "2006-01-02 15:04:05.999999Z07:00"
			default:
				return xerrors.Invalid(Flags.RFC3339)
			}
		} else {
			layout = time.UnixDate
		}
	}

	if len(Flags.Date) == 0 {
		t = time.Now()
	} else if d, err := parse(Flags.Date); err != nil {
		return err
	} else {
		t = d
	}

	if Flags.UTC {
		t = t.UTC()
	}

	_, err = fmt.Println(t.Format(layout))
	return err
}

func parse(s string) (time.Time, error) {
	for _, layout := range []string{
		"010215042006.05",            // MMDDhhmmCCYY.ss
		"01/02/2006 15:04:05.999999", // US
		"01/02/2006 15:04:05.9999",
		"01/02/2006 15:04:05.99",
		"01/02/2006 15:04:05",
		"02/01/2006 15:04:05.999999", // EU
		"02/01/2006 15:04:05.9999",
		"02/01/2006 15:04:05.99",
		"02/01/2006 15:04:05",
		time.DateTime,    // "2006-01-02 15:04:05"
		time.UnixDate,    // "Mon Jan _2 15:04:05 MST 2006"
		time.RubyDate,    // "Mon Jan 02 15:04:05 -0700 2006"
		time.Layout,      // "01/02 03:04:05PM '06 -0700"
		time.ANSIC,       // "Mon Jan _2 15:04:05 2006"
		time.RFC822,      // "02 Jan 06 15:04 MST"
		time.RFC822Z,     // "02 Jan 06 15:04 -0700"
		time.RFC850,      // "Monday, 02-Jan-06 15:04:05 MST"
		time.RFC1123,     // "Mon, 02 Jan 2006 15:04:05 MST"
		time.RFC1123Z,    // "Mon, 02 Jan 2006 15:04:05 -0700"
		time.RFC3339Nano, // "2006-01-02T15:04:05.999999999Z07:00"
		time.RFC3339,     // "2006-01-02T15:04:05Z07:00"
		time.Kitchen,     // "3:04PM"
		time.StampNano,   // "Jan _2 15:04:05.000000000"
		time.StampMicro,  // "Jan _2 15:04:05.000000"
		time.StampMilli,  // "Jan _2 15:04:05.000"
		time.Stamp,       // "Jan _2 15:04:05"
	} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, err
		}
	}
	return time.Time{}, xerrors.Invalid(s)
}
