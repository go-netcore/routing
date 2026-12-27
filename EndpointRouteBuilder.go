// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"fmt"
	"strings"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing/internal"
)

// EndpointRouteBuilder is the default IEndpointRouteBuilder implementation.
//
// It registers endpoints in the application's routing.IEndpointDataSource.
// Configure routes from a single goroutine before serving traffic. After
// ApplicationStarted, Map calls panic (fail fast) and do not change the active
// route table.
type EndpointRouteBuilder struct {
	_applicationBuilder http.IApplicationBuilder
	_sources            routing.IEndpointDataSource
	_pattern            *internal.RoutePatternCollection
}

func (t *EndpointRouteBuilder) Ctor() {}

func (t *EndpointRouteBuilder) Ctor_(app http.IApplicationBuilder) {
	t.Ctor()
	if app == nil {
		panic("[EndpointRouteBuilder] error: constructor argument is nil")
	}
	t._applicationBuilder = app
	t._sources = ginject.GetRequiredService[routing.IEndpointDataSource](app.ApplicationServices().Get())
	t._pattern = ginject.GetRequiredService[*internal.RoutePatternCollection](app.ApplicationServices().Get())
}

// CreateApplicationBuilder creates a new child application builder for
// endpoint middleware.
func (t *EndpointRouteBuilder) CreateApplicationBuilder() http.IApplicationBuilder {
	return t._applicationBuilder.New()
}

// DataSources returns the endpoint data source registered in the application's
// service provider.
func (t *EndpointRouteBuilder) DataSources() routing.IEndpointDataSource {
	return t._sources
}

// RoutePatterns returns the route pattern registration interface used by the
// built-in endpoint data source.
func (t *EndpointRouteBuilder) RoutePatterns() IRoutePatternCollection {
	if t._pattern == nil {
		return nil
	}
	return t._pattern
}

// ServiceProvider returns the application's service provider.
func (t *EndpointRouteBuilder) ServiceProvider() core.IServiceProvider {
	return t._applicationBuilder.ApplicationServices().Get()
}

// MapGet registers handler for HTTP GET requests to path. The path is
// normalized before registration, and handler must not be nil. Filters added
// to the returned builder apply only to this endpoint.
func (t *EndpointRouteBuilder) MapGet(path string, handler http.RequestHandler) IEndpointFilterBuilder {
	return t._mapRoute(path, handler, methods.GET)
}

// MapPost registers handler for HTTP POST requests to path. The path is
// normalized before registration, and handler must not be nil. Filters added
// to the returned builder apply only to this endpoint.
func (t *EndpointRouteBuilder) MapPost(path string, handler http.RequestHandler) IEndpointFilterBuilder {
	return t._mapRoute(path, handler, methods.POST)
}

// MapPut registers handler for HTTP PUT requests to path. The path is
// normalized before registration, and handler must not be nil. Filters added
// to the returned builder apply only to this endpoint.
func (t *EndpointRouteBuilder) MapPut(path string, handler http.RequestHandler) IEndpointFilterBuilder {
	return t._mapRoute(path, handler, methods.PUT)
}

// MapDelete registers handler for HTTP DELETE requests to path. The path is
// normalized before registration, and handler must not be nil. Filters added
// to the returned builder apply only to this endpoint.
func (t *EndpointRouteBuilder) MapDelete(path string, handler http.RequestHandler) IEndpointFilterBuilder {
	return t._mapRoute(path, handler, methods.DELETE)
}

func (t *EndpointRouteBuilder) _mapRoute(path string, handler http.RequestHandler, method methods.HttpMethod) IEndpointFilterBuilder {
	t.assertRegistrationOpen()
	if handler == nil {
		panic("endpoint request handler cannot be nil")
	}
	var services core.IServiceProvider
	if t._applicationBuilder != nil {
		services = t._applicationBuilder.ApplicationServices().Get()
	}
	filters := core.New[*EndpointFilterBuilder](services)
	t._map(path, handler, method, filters)
	return filters
}

func (t *EndpointRouteBuilder) assertRegistrationOpen() {
	if t._pattern.IsStarted() {
		panic("EndpointRouteBuilder: route registration is not allowed after ApplicationStarted")
	}
}

func (t *EndpointRouteBuilder) _map(path string, handler http.RequestHandler, method methods.HttpMethod, filters *EndpointFilterBuilder) {
	t.assertRegistrationOpen()
	if handler == nil {
		panic("endpoint request handler cannot be nil")
	}

	path = internal.NormalizeEndpointPath(path)
	metadata := core.New[*internal.EndpointMetadataCollection]()
	if filters != nil {
		if collection := filters.Collection(); collection != nil {
			metadata.Set("__endpoint_filters", collection)
		}
	}

	endpoint := core.New[*Endpoint](path, handler, metadata)
	if strings.ContainsAny(path, "{}") {
		if err := t._pattern.Add(method, path, endpoint); err != nil {
			panic(fmt.Sprintf("EndpointRouteBuilder: %v", err))
		}
		return
	}
	endpoints := t._sources.Endpoints()

	if _, ok := endpoints[method]; !ok {
		endpoints[method] = make(map[string]routing.IEndpoint)
	}
	endpoints[method][path] = endpoint
}
