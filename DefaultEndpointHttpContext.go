// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/http"
)

type DefaultEndpointHttpContext struct {
	http.DefaultHttpContext
}
func (t *DefaultEndpointHttpContext) Ctor() {}
func (t *DefaultEndpointHttpContext) Ctor_(feature features.IFeatureCollection) {
	e := &EndpointFeature{}
	e.Ctor()
	feature.Set(core.TypeOf[routing.IEndpointFeature](), e)
	t.DefaultHttpContext.Ctor_(feature)
}

func (t *DefaultEndpointHttpContext) Ctor__(context http.DefaultHttpContext) {
	e := &EndpointFeature{}
	e.Ctor()
	context.Features().Set(core.TypeOf[routing.IEndpointFeature](), e)
	t.DefaultHttpContext = context
}

func (t *DefaultEndpointHttpContext) GetEndPoint() routing.IEndpoint {
	feature := t.Features().Get(core.TypeOf[routing.IEndpointFeature]())
	if feature != nil {
		return feature.(routing.IEndpointFeature).Endpoint().Get()
	}
	return nil
}

func (t *DefaultEndpointHttpContext) SetEndPoint(endpoint routing.IEndpoint) {
	feature := t.Features().Get(core.TypeOf[routing.IEndpointFeature]())
	if feature != nil {
		feature.(routing.IEndpointFeature).Endpoint().Set(endpoint)
	} else {
		panic("set endpoint error")
	}
}
