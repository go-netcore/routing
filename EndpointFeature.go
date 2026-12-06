// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

type EndpointFeature struct {
	_endpoint routing.IEndpoint
}

func (t *EndpointFeature) Ctor() {}

func (t *EndpointFeature) Endpoint() core.Property[routing.IEndpoint] {
	return core.PropertyFactory(func() routing.IEndpoint {
		return t._endpoint
	}, func(s routing.IEndpoint) {
		t._endpoint = s
	})
}
