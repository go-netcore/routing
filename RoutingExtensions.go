// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"fmt"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/logging"
)

const endpointRouteBuilderProperty = "__Endpoint_Route_Builder"

// UseDefaultRouting register default routing service to DI container,
// using the default implementation EndpointRouteBuilder of
// IEndpointRouteBuilder to build routes.
func UseDefaultRouting(app http.IApplicationBuilder) http.IApplicationBuilder {
	return UseRouting[*EndpointRouteBuilder](app)
}

// UseDefaultEndpoints configure endpoints for HTTP. When enablelog is true,
// successful endpoint execution emits an INFORMATION log. Failure and
// cancellation logs are always emitted. enablelog adds per-request logging
// overhead, so production and high-throughput workloads should pass false.
//
// Must be paired with UseDefaultRouting for use.
func UseDefaultEndpoints(configure func(endpoints IEndpointRouteBuilder), enablelog bool, app http.IApplicationBuilder) {
	if configure == nil {
		panic("UseDefaultEndpoints: configure function cannot be nil")
	}
	builder, ok := endpointRouteBuilderFrom(app)
	if !ok {
		panic("UseDefaultEndpoints: endpoint route builder is not registered; call UseDefaultRouting first")
	}
	configure(builder)
	app.UseMiddleware(&EndpointMiddleware{}, enablelog)
}

// UseRouting register routing service to DI container, generic parameter
// 'TBuilder' must be implements of the IEndpointRouteBuilder.
func UseRouting[TBuilder IEndpointRouteBuilder](app http.IApplicationBuilder) http.IApplicationBuilder {
	var builder IEndpointRouteBuilder
	if existing, ok := endpointRouteBuilderFrom(app); ok {
		typed, compatible := existing.(TBuilder)
		if !compatible {
			var expected TBuilder
			panic(fmt.Sprintf("UseRouting: endpoint route builder type %T is incompatible with %T", existing, expected))
		}
		builder = typed
	} else {
		builder = core.New[TBuilder](app)
	}
	app.SetProperty(endpointRouteBuilderProperty, builder)
	app.UseMiddleware(&EndpointRoutingMiddleware{})
	return app
}

// UseEndpoints configure endpoints for HTTP, generic parameter
// 'TBuilder' must be implements of the IEndpointRouteBuilder. When enablelog is
// true, successful endpoint execution emits an INFORMATION log. Failure and
// cancellation logs are always emitted. enablelog adds per-request logging
// overhead, so production and high-throughput workloads should pass false.
//
// Must be paired with UseRouting[TBuilder] for use.
func UseEndpoints[TBuilder IEndpointRouteBuilder](configure func(endpoints TBuilder), enablelog bool, app http.IApplicationBuilder) {
	if configure == nil {
		panic("UseEndpoints: configure function cannot be nil")
	}
	builder, ok := endpointRouteBuilderFrom(app)
	if !ok {
		panic("UseEndpoints: endpoint route builder is not registered; call UseRouting first")
	}
	typed, compatible := builder.(TBuilder)
	if !compatible {
		panic("UseRouting and UseEndpoints have inconsistent generic parameters")
	}
	configure(typed)
	app.UseMiddleware(&EndpointMiddleware{}, enablelog)
}

// AddRouting register the necessary components of the routing
// service to the DI container.
func AddRouting(services ginject.IServiceCollection) {
	if services == nil {
		panic("AddRouting: service collection cannot be nil")
	}
	services.TryAdd(core.TypeOf[routing.IEndpointDataSource](), core.TypeOf[*EndpointDataSource](), ginject.Singleton)
	services.TryAdd(core.TypeOf[logging.ILogger[EndpointRoutingMiddleware]](), core.TypeOf[*logging.GenericLogger[EndpointRoutingMiddleware]](), ginject.Singleton)
	services.TryAdd(core.TypeOf[logging.ILogger[EndpointMiddleware]](), core.TypeOf[*logging.GenericLogger[EndpointMiddleware]](), ginject.Singleton)
	services.TryAdd(core.TypeOf[http.IHttpContextFactory](), core.TypeOf[*DefaultHttpContextFactory](), ginject.Singleton)
}

func endpointRouteBuilderFrom(app http.IApplicationBuilder) (IEndpointRouteBuilder, bool) {
	if app == nil {
		panic("routing: application builder cannot be nil")
	}
	value, ok := app.GetProperty(endpointRouteBuilderProperty)
	if !ok || value == nil {
		return nil, false
	}
	builder, ok := value.(IEndpointRouteBuilder)
	if !ok {
		panic(fmt.Sprintf("routing: property %q has unexpected type %T", endpointRouteBuilderProperty, value))
	}
	return builder, true
}
