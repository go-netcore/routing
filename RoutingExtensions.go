// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/logging"
)

// UseDefaultRouting register default routing service to DI container,
// using the default implementation EndpointRouteBuilder of
// IEndpointRouteBuilder to build routes.
func UseDefaultRouting(app http.IApplicationBuilder) http.IApplicationBuilder {
	return UseRouting[*EndpointRouteBuilder](app)
}

// UseDefaultEndpoints configure endpoints for HTTP.
//
// Must be paired with UseDefaultRouting for use.
func UseDefaultEndpoints(configure func(endpoints IEndpointRouteBuilder), app http.IApplicationBuilder) {
	if obj, ok := app.Properties()["__Endpoint_Route_Builder"]; ok {
		builder := obj.(IEndpointRouteBuilder)
		configure(builder)
	}
	app.UseMiddleware(&EndpointMiddleware{})
}

// UseRouting register routing service to DI container, generic parameter
// 'TBuilder' must be implements of the IEndpointRouteBuilder.
func UseRouting[TBuilder IEndpointRouteBuilder](app http.IApplicationBuilder) http.IApplicationBuilder {
	var builder IEndpointRouteBuilder
	if obj, ok := app.Properties()["__Global"]; ok {
		builder = obj.(IEndpointRouteBuilder)
	} else {
		builder = core.New[TBuilder](app)
	}
	app.Properties()["__Endpoint_Route_Builder"] = builder
	if _, ok := app.Properties()["__Action"]; !ok {
		app.Properties()["__Action"] = UseRouting[TBuilder]
	}
	app.UseMiddleware(&EndpointRoutingMiddleware{})
	return app
}



// UseEndpoints configure endpoints for HTTP, generic parameter
// 'TBuilder' must be implements of the IEndpointRouteBuilder.
//
// Must be paired with UseRouting[TBuilder] for use.
func UseEndpoints[TBuilder IEndpointRouteBuilder](configure func(endpoints TBuilder), app http.IApplicationBuilder) {
	if obj, ok := app.Properties()["__Endpoint_Route_Builder"]; ok {
		if builder, o := obj.(TBuilder); o {
			configure(builder)
		} else {
			panic("UseRouting and UseEndpoints have inconsistent generic parameters")
		}
	}
	app.UseMiddleware(&EndpointMiddleware{})
}

// AddRouting register the necessary components of the routing
// service to the DI container.
func AddRouting(services ginject.IServiceCollection) {
	ginject.AddSingleton[routing.IEndpointDataSource, *EndpointDataSource](services)
	ginject.AddSingleton[logging.ILogger[EndpointRoutingMiddleware], *logging.GenericLogger[EndpointRoutingMiddleware]](services)
	ginject.AddSingleton[logging.ILogger[EndpointMiddleware], *logging.GenericLogger[EndpointMiddleware]](services)
	services.TryAdd(core.TypeOf[http.IHttpContextFactory](), core.TypeOf[*DefaultHttpContextFactory](), 0)
}
