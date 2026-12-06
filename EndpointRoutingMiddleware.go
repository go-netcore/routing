// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"fmt"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/logging"
)

type EndpointRoutingMiddleware struct {
	_source routing.IEndpointDataSource
	_logger logging.ILogger[EndpointRoutingMiddleware]
}

func (t *EndpointRoutingMiddleware) Ctor() {}

func (t *EndpointRoutingMiddleware) Ctor_(source routing.IEndpointDataSource, logger logging.ILogger[EndpointRoutingMiddleware]) {
	t._source = source
	t._logger = logger
}

func (t *EndpointRoutingMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	context := requireRoutingContext(ctx, "EndpointRoutingMiddleware")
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
	path := normalizeEndpointPath(context.Request().Path().Get())
	if endpoint := t.findEndpoint(method, path); endpoint != nil {
		context.SetEndPoint(endpoint)
	}
	return next(context)
}

func (t *EndpointRoutingMiddleware) findEndpoint(method methods.HttpMethod, path string) routing.IEndpoint {
	if source, ok := t._source.(routing.IEndpointDataSourceLookup); ok {
		endpoint, _ := source.TryGetEndpoint(method, path)
		return endpoint
	}
	if source, ok := t._source.(*EndpointDataSource); ok {
		return source.getEndpoint(method, path)
	}
	return t._source.Endpoints()[method][path]
}

func requireRoutingContext(ctx http.IHttpContext, component string) routing.IHttpContext {
	if ctx == nil {
		panic(fmt.Sprintf("%s: http context cannot be nil", component))
	}
	context, ok := ctx.(routing.IHttpContext)
	if !ok {
		panic(fmt.Sprintf("%s: http context %T does not implement routing.IHttpContext", component, ctx))
	}
	return context
}
