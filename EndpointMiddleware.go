// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"fmt"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/logging"
)

type EndpointMiddleware struct {
	_logger logging.ILogger[EndpointMiddleware]
	_enable bool
}

func (t *EndpointMiddleware) Ctor() {}

func (t *EndpointMiddleware) Ctor_(logger logging.ILogger[EndpointMiddleware], enable bool) {
	t._logger = logger
	t._enable = enable
}

func (t *EndpointMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	context := requireRoutingContext(ctx, "EndpointMiddleware")
	if next == nil {
		panic("EndpointMiddleware: next handler cannot be nil")
	}
	endpoint := context.GetEndPoint()
	if endpoint == nil {
		return next(context)
	}
	handler := endpoint.RequestHandler()
	if handler == nil {
		panic(fmt.Sprintf("EndpointMiddleware: endpoint %q has no request handler", endpoint.DisplayName()))
	}

	endpointTask, invokeErr := invokeEndpointHandler(handler, context, endpoint.DisplayName())
	if invokeErr != nil {
		endpointTask = threading.RunTaskWithError(func(...any) error {
			return invokeErr
		}, nil)
	}

	return endpointTask.Finally(func(...any) {
		context.SetEndPoint(nil)
		t.logResult(endpoint, endpointTask)
	})
}

func invokeEndpointHandler(handler http.RequestHandler, context http.IHttpContext, name string) (task threading.Task, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("EndpointMiddleware: endpoint %q panicked: %v", name, recovered)
		}
	}()
	task = handler(context)
	if task == nil {
		err = fmt.Errorf("EndpointMiddleware: endpoint %q returned a nil task", name)
	}
	return task, err
}

func (t *EndpointMiddleware) logResult(endpoint routing.IEndpoint, task threading.Task) {
	if t._logger == nil {
		return
	}
	if task.IsCanceled() {
		if t._logger.IsEnabled(logging.ERROR) {
			err := endpointTaskError(task)
			if err == nil {
				err = fmt.Errorf("request task failed or was canceled")
			}
			t._logger.Log(logging.ERROR, "endpoint execute error - %s - %s", endpoint.DisplayName(), err.Error())
		}
		return
	}
	if t._enable && t._logger.IsEnabled(logging.INFORMATION) {
		t._logger.Log(logging.INFORMATION, "endpoint executed - %s", endpoint.DisplayName())
	}
}

func endpointTaskError(task threading.Task) error {
	if failed, ok := task.(threading.TaskWithError); ok {
		return failed.Error()
	}
	return nil
}
