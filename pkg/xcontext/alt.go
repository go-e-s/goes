// Copyright © 2023-2026 Platina Systems, Inc. All rights reserved.
// Use of this source code is governed by the BSD-style license
// described in the golang/LICENSE file.

package xcontext

import "context"

// If present, return the alternate value in context;
// otherwise, return what's pointed to by the default key.
func Value[T any](ctx context.Context, key *T) T {
	if t := ctx.Value(key); t != nil {
		if v, ok := t.(T); ok {
			return v
		}
	}
	return *key
}

// Preempt context with an alternate value referenced by a pointer to its
// default.
//
//	f, _ := os.Open(FILE)
//	ctx = WithAlt(ctx, &io.Stdin, f)
//
//	Value(ctx, &os.Stdin).Read(buf)
func WithAlt[T any](ctx context.Context, key *T, value T) context.Context {
	return context.WithValue(ctx, key, value)
}
