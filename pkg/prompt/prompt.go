// Copyright © 2026 Tom Grennan. All rights reserved.
// Use of this source code is governed by the GPL-2 license described in the
// LICENSE file.

// Package prompt provides these GOOS or build tag selected ways to [Input]
// user dialog.
//
//   - On darwin and ios, pop-up a dialog box with an [os/exec.Command]
//     executed osascript.
//   - On all other unix systems, toggle echo with
//     [golang.org/x/sys/unix.IoctlGetTermios]/IoctlSetTermios
//     before and after scanning hidden input;
//     otherwise, scan echoed input.
//   - On windows and plan9 systems,
//     [golang.org/x/term.ReadPassword] hidden input;
//     otherwise, scan echoed input.
package prompt
