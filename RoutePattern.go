// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

type RoutePattern struct {
	_defaults       map[string]any
	_requiredValues map[string]any
	_rawText        string
}

func (t *RoutePattern) SeparatorString() string { return "/" }

func (t *RoutePattern) Defaults() map[string]any {
	return t._defaults
}
func (t *RoutePattern) RequiredValues() map[string]any {
	return t._requiredValues
}

func (t *RoutePattern) RawText() string { return t._rawText }
