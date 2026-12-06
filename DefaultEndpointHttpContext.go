// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"fmt"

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
	if feature == nil {
		panic("DefaultEndpointHttpContext: feature collection cannot be nil")
	}
	t.DefaultHttpContext.Ctor_(feature)
	ensureEndpointFeature(feature)
}

func (t *DefaultEndpointHttpContext) Ctor__(context http.DefaultHttpContext) {
	t.DefaultHttpContext = context
	ensureEndpointFeature(t.Features())
}

func (t *DefaultEndpointHttpContext) GetEndPoint() routing.IEndpoint {
	return t.endpointFeature().Endpoint().Get()
}

func (t *DefaultEndpointHttpContext) SetEndPoint(endpoint routing.IEndpoint) {
	t.endpointFeature().Endpoint().Set(endpoint)
}

func ensureEndpointFeature(feature features.IFeatureCollection) {
	value := feature.Get(core.TypeOf[routing.IEndpointFeature]())
	if value == nil {
		endpointFeature := &EndpointFeature{}
		endpointFeature.Ctor()
		feature.Set(core.TypeOf[routing.IEndpointFeature](), endpointFeature)
		return
	}
	if _, ok := value.(routing.IEndpointFeature); !ok {
		panic(fmt.Sprintf("DefaultEndpointHttpContext: feature %T does not implement routing.IEndpointFeature", value))
	}
}

func (t *DefaultEndpointHttpContext) endpointFeature() routing.IEndpointFeature {
	value := t.Features().Get(core.TypeOf[routing.IEndpointFeature]())
	if value == nil {
		panic("DefaultEndpointHttpContext: endpoint feature is not available")
	}
	feature, ok := value.(routing.IEndpointFeature)
	if !ok {
		panic(fmt.Sprintf("DefaultEndpointHttpContext: feature %T does not implement routing.IEndpointFeature", value))
	}
	return feature
}
