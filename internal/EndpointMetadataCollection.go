// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

type EndpointMetadataCollection struct {
	_cache map[string][]any
}

func (t *EndpointMetadataCollection) Ctor() {
	t._cache = make(map[string][]any)
}

func (t *EndpointMetadataCollection) Get(key string) []any {
	if r, ok := t._cache[key]; ok {
		return r
	}
	return nil
}

func (t *EndpointMetadataCollection) Set(key string, value any) {
	if r, ok := t._cache[key]; ok {
		t._cache[key] = append(r, value)
	} else {
		t._cache[key] = []any{value}
	}
}
