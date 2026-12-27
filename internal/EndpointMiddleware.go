// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"fmt"
	"strings"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/logging"
)

type EndpointMiddleware struct {
	_logger logging.ILogger[EndpointMiddleware]
	_enable bool
}

const endpointFiltersMetadataKey = "__endpoint_filters"

func (t *EndpointMiddleware) Ctor() {}

func (t *EndpointMiddleware) Ctor_(logger *logging.Logger[EndpointMiddleware], enable bool) {
	t._logger = logger
	t._enable = enable
}

func (t *EndpointMiddleware) InvokeAsync(ctx http.IHttpContext, next http.RequestHandler) threading.Task {
	context := RequireRoutingContext(ctx, "EndpointMiddleware")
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

	filters, filterErr := endpointFilters(endpoint)
	var endpointTask threading.Task
	var invokeErr error
	if filterErr == nil {
		endpointTask, invokeErr = t.invokeEndpoint(handler, context, endpoint.DisplayName(), filters)
	} else {
		invokeErr = filterErr
	}
	if invokeErr != nil {
		endpointTask = threading.RunTaskWithError(func(...any) error {
			return invokeErr
		}, nil)
	}

	return endpointTask.Finally(func(...any) {
		context.SetEndPoint(nil)
		t.LogResult(endpoint, endpointTask)
	})
}

func (t *EndpointMiddleware) invokeEndpoint(handler http.RequestHandler, context http.IHttpContext, name string, filters []routing.IEndpointFilter) (threading.Task, error) {
	if len(filters) == 0 {
		return t.InvokeEndpointHandler(handler, context, name)
	}
	return t.invokeFilters(filters, 0, handler, context, name), nil
}

// invokeFilters 按注册顺序执行过滤器；过滤器成功返回 nil 时继续，
// 返回非 nil error 或任务失败时短路后续过滤器与端点处理器。
func (t *EndpointMiddleware) invokeFilters(filters []routing.IEndpointFilter, index int, handler http.RequestHandler, context http.IHttpContext, name string) threading.Task {
	for ; index < len(filters); index++ {
		filter := filters[index]
		filterTask, err := t.invokeEndpointFilter(filter, context, name)
		if err != nil {
			return t.failEndpointFilter(context, err)
		}
		if threading.TaskStateOf(filterTask) == threading.TaskSucceeded {
			if err := endpointFilterResultError(filterTask.Result()); err != nil {
				return t.failEndpointFilter(context, err)
			}
			continue
		}

		current := filterTask
		nextIndex := index + 1
		return threading.ContinueWithTask(filterTask, func(sourceErr error) threading.Task {
			if sourceErr != nil {
				return t.failEndpointFilter(context, sourceErr)
			}
			if err := endpointFilterResultError(current.Result()); err != nil {
				return t.failEndpointFilter(context, err)
			}
			return t.invokeFilters(filters, nextIndex, handler, context, name)
		})
	}

	task, err := t.InvokeEndpointHandler(handler, context, name)
	if err != nil {
		return threading.FromError(err)
	}
	return task
}

// failEndpointFilter 在过滤器短路时结束尚未启动的响应，并保留过滤器显式设置的状态码。
func (t *EndpointMiddleware) failEndpointFilter(context http.IHttpContext, err error) threading.Task {
	response := context.Response()
	if response == nil || response.HasStarted() {
		return threading.FromError(err)
	}
	status := response.StatusCode().Get()
	if status == 0 || status == 200 {
		response.StatusCode().Set(500)
	}
	complete := response.CompleteAsync()
	if complete == nil {
		return threading.FromError(err)
	}
	return threading.ContinueWithTask(complete, func(error) threading.Task {
		return threading.FromError(err)
	})
}

func (t *EndpointMiddleware) invokeEndpointFilter(filter routing.IEndpointFilter, context http.IHttpContext, name string) (task threading.TaskAny[any], err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			task = nil
			err = fmt.Errorf("EndpointMiddleware: filter %T for endpoint %q panicked: %v", filter, name, recovered)
		}
	}()
	if filter == nil {
		return nil, fmt.Errorf("EndpointMiddleware: endpoint %q contains a nil filter", name)
	}
	task = filter.OnRouting(context)
	if task == nil {
		return nil, fmt.Errorf("EndpointMiddleware: filter %T for endpoint %q returned a nil task", filter, name)
	}
	return task, nil
}

func (t *EndpointMiddleware) InvokeEndpointHandler(handler http.RequestHandler, context http.IHttpContext, name string) (task threading.Task, err error) {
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

func (t *EndpointMiddleware) LogResult(endpoint routing.IEndpoint, task threading.Task) {
	if t._logger == nil {
		return
	}
	if task.IsCanceled() {
		if t._logger.IsEnabled(logging.ERROR) {
			err := t.EndpointTaskError(task)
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

func (t *EndpointMiddleware) EndpointTaskError(task threading.Task) error {
	if failed, ok := task.(threading.TaskWithError); ok {
		return failed.Error()
	}
	return nil
}

func endpointFilterResultError(result any) error {
	if err, ok := result.(error); ok {
		return err
	}
	return nil
}

func endpointFilters(endpoint routing.IEndpoint) ([]routing.IEndpointFilter, error) {
	metadata := endpoint.Metadata()
	if metadata == nil {
		return nil, nil
	}
	values := metadata.Get(endpointFiltersMetadataKey)
	if len(values) == 0 {
		return nil, nil
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("EndpointMiddleware: endpoint %q expects one filter collection, got %d", endpoint.DisplayName(), len(values))
	}
	collection, ok := values[0].(*EndpointFilterCollection)
	if !ok || collection == nil {
		return nil, fmt.Errorf("EndpointMiddleware: endpoint %q has invalid filter metadata type %T", endpoint.DisplayName(), values[0])
	}
	return collection.Filters(), nil
}

func NormalizeEndpointPath(path string) string {
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

func RequireRoutingContext(ctx http.IHttpContext, component string) routing.IHttpContext {
	if ctx == nil {
		panic(fmt.Sprintf("%s: http context cannot be nil", component))
	}
	context, ok := ctx.(routing.IHttpContext)
	if !ok {
		panic(fmt.Sprintf("%s: http context %T does not implement routing.IHttpContext", component, ctx))
	}
	return context
}
