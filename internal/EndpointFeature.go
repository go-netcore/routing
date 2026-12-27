// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

type EndpointFeature struct {
	_once     sync.Once
	_mu       sync.RWMutex
	_endpoint routing.IEndpoint
	_property core.Property[routing.IEndpoint]
}

func (t *EndpointFeature) Ctor() {
	t.Endpoint()
}

func (t *EndpointFeature) Endpoint() core.Property[routing.IEndpoint] {
	t._once.Do(func() {
		t._property = core.PropertyFactory(func() routing.IEndpoint {
			t._mu.RLock()
			defer t._mu.RUnlock()
			return t._endpoint
		}, func(s routing.IEndpoint) {
			t._mu.Lock()
			defer t._mu.Unlock()
			t._endpoint = s
		})
	})
	return t._property
}
