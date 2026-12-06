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

type EndpointMiddleware struct {
	_logger logging.ILogger[EndpointMiddleware]
}

func (t *EndpointMiddleware) Ctor() {}

func (t *EndpointMiddleware) Ctor_(logger logging.ILogger[EndpointMiddleware]) {
	t._logger = logger
}

func (t *EndpointMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	context := ctx.(routing.IHttpContext)
	endpoint := context.GetEndPoint()
	if endpoint != nil {
		if endpoint.RequestHandler() != nil {
			if !t._logger.IsEnabled(logging.INFORMATION) {
				return endpoint.RequestHandler()(context)
			}
			return endpoint.RequestHandler()(context).ContinueWith(func(states ...any) {
				states[0].(routing.IHttpContext).SetEndPoint(nil)
				t._logger.Log(logging.INFORMATION, "endpoint executed - %s", endpoint.DisplayName())
			}, context).Catch(func(err error) {
				t._logger.Log(logging.ERROR,"endpoint execute error - %s - %s", endpoint.DisplayName(), err.Error())
			})
		}
	}
	return next(context)
}
