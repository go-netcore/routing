// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"fmt"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing/internal"
)

const endpointRouteBuilderProperty = "__Endpoint_Route_Builder"

// UseDefaultRouting installs the built-in routing middleware using the default
// EndpointRouteBuilder implementation of IEndpointRouteBuilder to build routes.
func UseDefaultRouting(app http.IApplicationBuilder) http.IApplicationBuilder {
	return UseRouting[*EndpointRouteBuilder](app)
}

// UseDefaultEndpoints configures endpoints through the registered
// IEndpointRouteBuilder and installs the built-in endpoint execution middleware.
// When enablelog is true, successful endpoint execution emits an INFORMATION log.
// Failure and cancellation logs are always emitted. enablelog adds per-request
// logging overhead, so production and high-throughput workloads should pass false.
//
// Must be paired with UseDefaultRouting or UseRouting.
func UseDefaultEndpoints(configure func(endpoints IEndpointRouteBuilder), enablelog bool, app http.IApplicationBuilder) {
	if configure == nil {
		panic("UseDefaultEndpoints: configure function cannot be nil")
	}
	builder, ok := endpointRouteBuilderFrom(app)
	if !ok {
		panic("UseDefaultEndpoints: endpoint route builder is not registered; call UseDefaultRouting first")
	}
	configure(builder)
	app.UseMiddleware(&internal.EndpointMiddleware{}, enablelog)
}

// UseRouting installs the built-in routing middleware using TBuilder as the
// endpoint route builder. TBuilder must implement IEndpointRouteBuilder.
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
	app.UseMiddleware(&internal.EndpointRoutingMiddleware{}, applyRouteValues)
	return app
}

// UseEndpoints configures endpoints through the registered TBuilder and installs
// the built-in endpoint execution middleware. TBuilder must implement
// IEndpointRouteBuilder. When enablelog is true, successful endpoint execution
// emits an INFORMATION log. Failure and cancellation logs are always emitted.
// enablelog adds per-request logging overhead, so production and high-throughput
// workloads should pass false.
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
	app.UseMiddleware(&internal.EndpointMiddleware{}, enablelog)
}

// AddRouting registers the routing services in the DI container.
func AddRouting(services ginject.IServiceCollection) {
	if services == nil {
		panic("AddRouting: service collection cannot be nil")
	}
	services.TryAdd(core.TypeOf[routing.IEndpointDataSource](), core.TypeOf[*internal.EndpointDataSource](), ginject.Singleton)
	services.TryAdd(core.TypeOf[*internal.RoutePatternCollection](), core.TypeOf[*internal.RoutePatternCollection](), ginject.Singleton)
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
