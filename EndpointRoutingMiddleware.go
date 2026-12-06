// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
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
	context := ctx.(routing.IHttpContext)
	endpoint := context.GetEndPoint()
	if endpoint != nil {
		t._logger.Log(logging.WARNING, "the context has endpoint '%s', routing skipped", endpoint.DisplayName())
		return endpoint.RequestHandler()(context)
	}
	return t.routing(context, next)
}

func (t *EndpointRoutingMiddleware) routing(context routing.IHttpContext, next http.RequestHandler) threading.Task {
	method := context.Request().Method().Get()
	path := context.Request().Path().Get()
	if endpoint, ok := t._source.Endpoints()[method][path]; ok {
		context.SetEndPoint(endpoint)
	}
	return next(context)
}
