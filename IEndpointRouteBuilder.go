// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

// IEndpointRouteBuilder defines the abstraction of endpoint builder
// for HTTP route.
type IEndpointRouteBuilder interface {
	// DataSources get the endpoint data source.
	DataSources() routing.IEndpointDataSource
	// ServiceProvider get the dependency injection container instance.
	ServiceProvider() core.IServiceProvider
	// CreateApplicationBuilder create application builder for
	// endpoint.
	CreateApplicationBuilder() http.IApplicationBuilder
	// MapGet map the specified path and handler to the endpoint of
	// the HTTP GET method.
	MapGet(path string, handler http.RequestHandler) IEndpointFilterBuilder
	// MapPost map the specified path and handler to the endpoint of
	// the HTTP POST method.
	MapPost(path string, handler http.RequestHandler) IEndpointFilterBuilder
	// MapPut map the specified path and handler to the endpoint of
	// the HTTP PUT method.
	MapPut(path string, handler http.RequestHandler) IEndpointFilterBuilder
	// MapDelete map the specified path and handler to the endpoint of
	// the HTTP DELETE method.
	MapDelete(path string, handler http.RequestHandler) IEndpointFilterBuilder
}
