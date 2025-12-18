// Copyright © 2025 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// See https://en.wikipedia.org/wiki/ANSI_escape_code
package ansi

import (
	"strconv"
	"strings"
)

const (
	// ControlSequenceIntroducer
	CSI = "\033["
	// SelectGraphicRendition (color and style)
	SGR = 'm'
)

type SGRn uint8
type SGRns []SGRn

const (
	Reset SGRn = iota
	Bold
	Dim
	Italic
	Underline
	SlowBlink
	RapidBlink
	Reverse
	Conceal
	Strike

	PrimaryFont
	Alt1Font
	Alt2Font
	Alt3Font
	Alt4Font
	Alt5Font
	Alt6Font
	Alt7Font
	Alt8Font
	Alt9Font
	Gothic

	DoubleLine
	NormalIntensity
)

const (
	BlackForeground SGRn = 30 + iota
	RedForeground
	GreenForeground
	YellowForeground
	BlueForeground
	PurpleForeground
	CyanForeground
	WhiteForeground
)

const (
	BlackBackground SGRn = 40 + iota
	RedBackground
	GreenBackground
	YellowBackground
	BlueBackground
	PurpleBackground
	CyanBackground
	WhiteBackground
)

const (
	GreyForeground SGRn = 90 + iota
	BrightRedForeground
	BrightGreenForeground
	BrightYellowForeground
	BrightBlueForeground
	BrightMagentaForeground
	BrightCyanForeground
	BrightrhiteForeground
)

const (
	GreyBackground SGRn = 100 + iota
	BrightRedBackground
	BrightGreenBackground
	BrightYellowBackground
	BrightBlueBackground
	BrightMagentaBackground
	BrightCyanBackground
	BrightrhiteBackground
)

var (
	// append 0..255 numbered color to Foreground and BackgroundRGB.
	//	fmt.Print(append(ForegroundCOLOR, 6), "green", Reset)
	ForegroundColor = SGRns{38, 5}
	BackgroundColor = SGRns{38, 5}
)

var (
	// append R,G,B numbered colors to Foreground and BackgroundRGB.
	//	fmt.Print(append(ForegroundRGB, 0, 128, 0), "green", Reset)
	ForegroundRGB = SGRns{38, 2}
	BackgroundRGB = SGRns{38, 2}
)

func (n SGRn) String() string {
	sb := new(strings.Builder)
	sb.WriteString(CSI)
	sb.WriteString(strconv.FormatUint(uint64(n), 10))
	sb.WriteRune(SGR)
	return sb.String()
}

func (ns SGRns) String() string {
	sb := new(strings.Builder)
	sb.WriteString(CSI)
	for i, n := range ns {
		if i > 0 {
			sb.WriteRune(';')
		}
		sb.WriteString(strconv.FormatUint(uint64(n), 10))
	}
	sb.WriteRune(SGR)
	return sb.String()
}
