// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "sync"

type EndpointMetadataCollection struct {
	_mu    sync.RWMutex
	_cache map[string][]any
}

func (t *EndpointMetadataCollection) Ctor() {
	t._mu.Lock()
	defer t._mu.Unlock()
	t._cache = make(map[string][]any)
}

func (t *EndpointMetadataCollection) Get(key string) []any {
	t._mu.RLock()
	defer t._mu.RUnlock()
	if r, ok := t._cache[key]; ok {
		return append([]any(nil), r...)
	}
	return nil
}

func (t *EndpointMetadataCollection) Set(key string, value any) {
	t._mu.Lock()
	defer t._mu.Unlock()
	if t._cache == nil {
		t._cache = make(map[string][]any)
	}
	if r, ok := t._cache[key]; ok {
		t._cache[key] = append(r, value)
	} else {
		t._cache[key] = []any{value}
	}
}
