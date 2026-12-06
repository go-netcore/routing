// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package routing provides endpoint routing for the GO-NETCORE HTTP
// pipeline.
//
// The package stores endpoints in an endpoint data source, resolves an exact
// method and path during the routing middleware, publishes the selected
// endpoint on the request context, and executes it in the endpoint middleware.
// It implements the contracts in github.com/go-netcore/abs/routing and supplies
// an HTTP context factory that adds endpoint state to the default context.
//
// The module does not listen on TCP, parse HTTP or HTTP/2, serve TLS, or provide
// route parameters, constraints, wildcards, or automatic 405 responses. Those
// concerns belong to the host and protocol modules. A host must construct an
// application builder with the services registered by AddRouting before using
// the routing extensions.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.2 or a compatible version,
// github.com/go-netcore/core v1.0.2 or a compatible version,
// github.com/go-netcore/ginject v1.0.1 or a compatible version,
// github.com/go-netcore/http v1.0.1 or a compatible version, and
// github.com/go-netcore/logging v1.0.1 or a compatible version are required.
//
// # Usage
//
// Register services once, then add routing and endpoints in order:
//
//	services := core.New[*ginject.ServiceCollection]()
//	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
//	routing.AddRouting(services)
//
//	var app abshttp.IApplicationBuilder = core.New[*netcorehttp.ApplicationBuilder](services.BuildServiceProvider(nil))
//	routing.UseDefaultRouting(app)
//	routing.UseDefaultEndpoints(func(endpoints routing.IEndpointRouteBuilder) {
//		endpoints.MapGet("/health", func(ctx abshttp.IHttpContext) threading.Task {
//			return ctx.Response().WriteAsync("ok", "text/plain; charset=utf-8", "utf-8", nil)
//		})
//	}, app)
//
// UseDefaultRouting installs EndpointRoutingMiddleware in the pipeline.
// UseDefaultEndpoints configures endpoints and installs EndpointMiddleware.
// Routing only selects an endpoint; EndpointMiddleware is the terminal component
// that invokes the handler and clears endpoint state after success, failure, or
// cancellation.
//
// # Matching
//
// The built-in EndpointDataSource supports GET, POST, PUT, and DELETE with exact
// static paths. Empty paths become "/", a missing leading slash is added, and
// trailing slashes are removed. Registration is concurrency-safe, Endpoints
// returns an independent two-level map snapshot, and the last registration for
// the same method and normalized path wins. HEAD, OPTIONS, PATCH, route
// parameters, constraints, wildcards, and automatic 405 handling are not
// implemented.
//
// Custom IEndpointDataSource implementations may implement
// IEndpointDataSourceLookup for an efficient single-endpoint lookup. Otherwise,
// routing calls Endpoints and reads the requested method and path from the
// returned snapshot. A data source must not allow concurrent mutation of a map
// after returning it.
//
// # Concurrency and lifecycle
//
// AddRouting is idempotent and registers the data source, endpoint-aware context
// factory, and loggers as singletons. Configure routing and endpoint
// registration before serving traffic. Endpoint selection and execution are
// request-scoped; the endpoint feature is cleared by EndpointMiddleware after
// the handler task finishes. Endpoint metadata Get methods return shallow slice
// copies, so stored values must not be mutated concurrently.
//
// RoutePattern is a public placeholder type. It is not used by exact-path
// matching and should not be treated as a complete ASP.NET-style route pattern.
//
// # Core Objects
//
//	IEndpointRouteBuilder
//	EndpointRouteBuilder
//	EndpointDataSource
//	Endpoint
//	EndpointFeature
package routing
