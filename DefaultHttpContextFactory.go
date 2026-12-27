// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
)

// DefaultHttpContextFactory creates endpoint-aware HTTP contexts.
type DefaultHttpContextFactory struct{}

func (t *DefaultHttpContextFactory) Ctor() {}

// Create creates an endpoint-aware HTTP context backed by features. It panics
// when features is nil or contains an invalid endpoint feature.
func (t *DefaultHttpContextFactory) Create(features features.IFeatureCollection) http.IHttpContext {
	context := &DefaultEndpointHttpContext{}
	context.Ctor_(features)
	return context
}
