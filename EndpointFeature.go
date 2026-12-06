// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"sync"

	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

type EndpointFeature struct {
	_mu       sync.RWMutex
	_endpoint routing.IEndpoint
}

func (t *EndpointFeature) Ctor() {}

func (t *EndpointFeature) Endpoint() core.Property[routing.IEndpoint] {
	return core.PropertyFactory(func() routing.IEndpoint {
		t._mu.RLock()
		defer t._mu.RUnlock()
		return t._endpoint
	}, func(s routing.IEndpoint) {
		t._mu.Lock()
		defer t._mu.Unlock()
		t._endpoint = s
	})
}
