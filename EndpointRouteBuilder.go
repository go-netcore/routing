// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing/internal"
)

type EndpointRouteBuilder struct {
	_applicationBuilder http.IApplicationBuilder
	_sources            routing.IEndpointDataSource
	_dataSource         *EndpointDataSource
}

func (t *EndpointRouteBuilder) Ctor() {}

func (t *EndpointRouteBuilder) Ctor_(app http.IApplicationBuilder) {
	t.Ctor()
	if app == nil {
		panic("[EndpointRouteBuilder] error: constructor argument is nil")
	}
	t._applicationBuilder = app
	t._sources = ginject.GetRequiredService[routing.IEndpointDataSource](app.ApplicationServices().Get())
	dataSource, ok := t._sources.(*EndpointDataSource)
	if !ok {
		panic("EndpointRouteBuilder: IEndpointDataSource must be *routing.EndpointDataSource")
	}
	t._dataSource = dataSource
}

func (t *EndpointRouteBuilder) CreateApplicationBuilder() http.IApplicationBuilder {
	return t._applicationBuilder.New()
}

func (t *EndpointRouteBuilder) DataSources() routing.IEndpointDataSource {
	return t._sources
}

func (t *EndpointRouteBuilder) ServiceProvider() core.IServiceProvider {
	return t._applicationBuilder.ApplicationServices().Get()
}

func (t *EndpointRouteBuilder) MapGet(path string, handler http.RequestHandler) {
	t._map(path, handler, methods.GET)
}

func (t *EndpointRouteBuilder) MapPost(path string, handler http.RequestHandler) {
	t._map(path, handler, methods.POST)
}

func (t *EndpointRouteBuilder) MapPut(path string, handler http.RequestHandler) {
	t._map(path, handler, methods.PUT)
}

func (t *EndpointRouteBuilder) MapDelete(path string, handler http.RequestHandler) {
	t._map(path, handler, methods.DELETE)
}

func (t *EndpointRouteBuilder) _map(path string, handler http.RequestHandler, method methods.HttpMethod) {
	t._dataSource.AddRequestHandler(path, handler, method, core.New[*internal.EndpointMetadataCollection]())
}
