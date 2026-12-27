// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/logging"
)

// EndpointRoutingMiddleware resolves the endpoint for each request and stores
// the selected endpoint and route values on the HTTP context.
type EndpointRoutingMiddleware struct {
	_source           routing.IEndpointDataSource
	_logger           logging.ILogger[EndpointRoutingMiddleware]
	_applyRouteValues func(http.IHttpContext, map[string]string)
}

func (t *EndpointRoutingMiddleware) Ctor() {}

func (t *EndpointRoutingMiddleware) CtorSource(source routing.IEndpointDataSource, applyRouteValues func(http.IHttpContext, map[string]string)) {
	t._source = source
	t._applyRouteValues = applyRouteValues
}

func (t *EndpointRoutingMiddleware) CtorSourceWithLogger(source routing.IEndpointDataSource, logger *logging.Logger[EndpointRoutingMiddleware], applyRouteValues func(http.IHttpContext, map[string]string)) {
	t.CtorSource(source, applyRouteValues)
	t._logger = logger
}

// InvokeAsync resolves the current request endpoint and publishes the selected
// endpoint and route values before invoking next.
func (t *EndpointRoutingMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	context := RequireRoutingContext(ctx, "EndpointRoutingMiddleware")
	if next == nil {
		panic("EndpointRoutingMiddleware: next handler cannot be nil")
	}
	if t._source == nil {
		panic("EndpointRoutingMiddleware: endpoint data source is not configured")
	}
	endpoint := context.GetEndPoint()
	if endpoint != nil {
		if t._logger != nil && t._logger.IsEnabled(logging.WARNING) {
			t._logger.Log(logging.WARNING, "the context has endpoint '%s', routing skipped", endpoint.DisplayName())
		}
		return next(context)
	}
	return t.routing(context, next)
}

func (t *EndpointRoutingMiddleware) routing(context routing.IHttpContext, next http.RequestHandler) threading.Task {
	method := context.Request().Method().Get()
	path := NormalizeEndpointPath(context.Request().Path().Get())
	if t._applyRouteValues != nil {
		t._applyRouteValues(context, nil)
	}

	endpoint, values, matched := t._source.TryGetEndpoint(method, path)
	if matched && endpoint != nil {
		context.SetEndPoint(endpoint)
		if len(values) > 0 && t._applyRouteValues != nil {
			t._applyRouteValues(context, values)
		}
	}
	return next(context)
}
