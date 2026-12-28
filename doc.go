// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

// Package routing provides endpoint routing for the GO-NETCORE HTTP
// pipeline.
//
// The package stores endpoints in an endpoint data source, resolves a method
// and path during routing middleware, publishes the selected endpoint and route
// values on the request context, and executes it in the built-in endpoint
// execution middleware.
// It implements the contracts in github.com/go-netcore/abs/routing and supplies
// an HTTP context factory that adds endpoint state to the default context.
//
// The module does not listen on TCP, parse HTTP or HTTP/2, serve TLS, or provide
// host matching, outbound route generation, or automatic 405 responses. Those
// concerns belong to the host and protocol modules. A host must construct an
// application builder with the services registered by AddRouting before using
// the routing extensions.
//
// # Requirements
//
// Go 1.21 or later, github.com/go-netcore/abs v1.0.9 or a compatible version,
// github.com/go-netcore/core v1.0.8 or a compatible version,
// github.com/go-netcore/ginject v1.0.8 or a compatible version,
// github.com/go-netcore/http v1.0.7 or a compatible version, and
// github.com/go-netcore/logging v1.0.6 or a compatible version are required.
//
// # Usage
//
// Register services once, then add routing and endpoints in order:
//
//	services := core.New[*ginject.ServiceCollection]()
//	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
//	routing.AddRouting(services)
//
//	var app abshttp.IApplicationBuilder = core.New[*netcorehttp.ApplicationBuilder](services.BuildServiceProvider())
//	routing.UseDefaultRouting(app)
//	routing.UseDefaultEndpoints(func(endpoints routing.IEndpointRouteBuilder) {
//		endpoints.MapGet("/health", func(ctx abshttp.IHttpContext) threading.Task {
//			return ctx.Response().WriteAsync("ok", "text/plain; charset=utf-8", "utf-8", nil)
//		})
//	}, false, app)
//
// UseDefaultRouting installs the built-in routing middleware in the pipeline.
// UseDefaultEndpoints configures endpoints and installs the built-in endpoint
// execution middleware.
// The enablelog argument controls successful endpoint INFORMATION logs; error
// and cancellation logs are always emitted.
//
// # Middleware order
//
// UseDefaultRouting and UseRouting must be installed before UseAuthorization
// and before CORS, endpoint filtering, or any other middleware that reads the
// selected endpoint. Once routing has selected an endpoint, authorization reads
// it from the request context; if routing runs later, the current authorization
// middleware sees no endpoint and allows the request through.
//
// UseDefaultEndpoints and UseEndpoints must be the final middleware in the
// pipeline. When an endpoint matches, the built-in endpoint execution middleware
// executes the endpoint handler and does not call next, so middleware registered
// after it is skipped for that request.
//
// With security middleware, the recommended order is:
//
//	UseAuthentication
//	UseRouting / UseDefaultRouting
//	UseAuthorization
//	UseEndpoints / UseDefaultEndpoints
//
// The current AuthenticationMiddleware does not read the selected endpoint, so
// UseAuthentication and UseRouting may be swapped without breaking the built-in
// pipeline. The hard constraints are that UseRouting precedes UseAuthorization
// and UseEndpoints is last.
//
// # Logging overhead
//
// enablelog is on the request hot path. When true, every successful request
// performs a logger level check, formats the message, and writes a log entry;
// with synchronous or disk-backed logging this can reduce throughput and
// increase tail latency. Production and high-throughput workloads should pass
// false. Failure, cancellation, and panic logs remain enabled regardless of
// this setting.
//
// Routing only selects an endpoint; the built-in endpoint execution middleware is
// the terminal component that invokes the handler and clears endpoint state after
// success, failure, or cancellation.
//
// # Matching
//
// Exact static paths always take precedence and are resolved with direct map
// lookup. Route patterns are evaluated only after an exact static miss. Empty
// paths become "/", a missing leading slash is added, and trailing slashes are
// removed. Exact static paths are stored independently per HTTP method; for the
// same method and normalized static path, the built-in EndpointRouteBuilder Map
// methods use last-registration-wins semantics, while MVC's builder rejects
// duplicate static endpoints during configuration. Path literals and route-value
// keys are case-sensitive, and host matching is not supported. The default
// EndpointRouteBuilder exposes MapGet, MapPost, MapPut, and MapDelete; MVC can
// also register PATCH endpoints. HEAD, OPTIONS, and automatic 405 handling are
// not implemented by the default builder.
//
// # Route patterns
//
// Paths passed to MapGet, MapPost, MapPut, or MapDelete are parsed and compiled
// as route patterns during registration when they contain "{}". MVC's
// AddGetWithUrl, AddPostWithUrl, AddPutWithUrl, AddPatchWithUrl, and
// AddDeleteWithUrl methods accept the same syntax after MVC joins and cleans the
// route fragments; repeated '/' separators and standalone '.' or '..' segments
// are collapsed before parsing, so avoid '..' unless traversing out of an
// intended prefix. When MVC lower-case route generation is enabled, only static
// segments from AddGroup, controller route names, and WithUrl are lowercased;
// the MapControllersRoute prefix is not lowercased, and parameter segments and
// constraint expressions keep their original case. Route patterns registered
// through EndpointRouteBuilder require the built-in endpoint data source.
//
// Supported elements are static segments ("/api/orders"), required parameters
// ("{id}"), optional parameters ("{id?}"), defaults ("{id=1}"), and trailing
// catch-alls ("{*path}").
//
// Template rules:
//
//   - An empty template becomes "/"; a missing leading slash is added; trailing
//     slashes are removed.
//   - A template must not contain a query string, fragment, or empty segment
//     ("//").
//   - Each segment must be a static literal or one complete parameter segment;
//     mixed segments such as "items-{id}" or "{controller}-{action}" are not
//     supported.
//   - Parameter names must start with an ASCII letter or underscore and may
//     continue with ASCII letters, digits, or underscores. A name may not be
//     repeated within one template.
//   - Optional parameters, default parameters, and catch-alls must be the final
//     segment. Catch-all parameters cannot have constraints.
//   - Literal matching is case-sensitive. Route-value keys preserve the exact
//     parameter name without case normalization.
//
// Built-in constraints follow the parameter name with ":constraint":
//
//   - "int" accepts a signed base-10 64-bit integer validated with
//     strconv.ParseInt.
//   - "guid" accepts a value validated with guid.TryParse from
//     github.com/go-netcore/core/guid.
//   - "minlength(n)" and "maxlength(n)" measure length in Unicode code points
//     (runes); n must be a non-negative integer.
//   - "regex(expr)" is compiled once during registration and implicitly anchored
//     to the whole segment as "^(?:expr)$".
//
// Constraints combine with optional and default syntax, such as "{id:int?}" and
// "{id:int=5}". A default value must satisfy its constraint or registration
// fails. Multiple constraints on one parameter are not supported. A failed
// constraint rejects only that candidate; routing continues trying other
// patterns for the same HTTP method and does not return 400.
//
// Pattern matching uses the following order:
//
//   - Patterns are bucketed by HTTP method and first literal segment. Templates
//     whose first segment is not a literal use the empty bucket, which is tried
//     after the matching literal bucket misses.
//   - Within a bucket, segments are compared from left to right using this
//     precedence: literal segment > constrained required parameter >
//     unconstrained required parameter > constrained optional/default parameter >
//     unconstrained optional/default parameter > catch-all.
//   - When priorities are equal, the template with fewer segments wins; if the
//     segment count is also equal, registration order is used.
//
// Under the same HTTP method, a duplicate normalized template or the same
// structural signature fails at registration. The structural signature compares
// literal segment text, segment kinds, constraint text, and
// required/optional/default mode while ignoring parameter names. For example,
// "/users/{id}" conflicts with "/users/{name}", and "/users/{id:int}" conflicts
// with "/users/{name:int}", while "/users/{id:int}" and "/users/{id:guid}" can
// coexist. Exact static paths may coexist with patterns.
//
// Registration errors panic in EndpointRouteBuilder and MVC route builders.
// Routing does not generate fallback 404, 405, or HEAD responses; an unmatched
// request continues to subsequent middleware.
//
// # Route values
//
// Route values from a successful pattern match are stored in the request-scoped
// IRouteValuesFeature. The interface is defined directly by the package root.
// Handlers can read the feature from the request context:
//
//	if feature, ok := ctx.Features().Get(core.TypeOf[routing.IRouteValuesFeature]()).(routing.IRouteValuesFeature); ok {
//		values := feature.RouteValues().Get()
//		id, exists := values["id"]
//		_ = id
//		_ = exists
//	}
//
// Required parameters write their key after a successful match; an absent
// optional parameter has no key; a missing default parameter writes its default
// value; and a catch-all always writes its key, with an empty string when no
// path segments remain. Built-in exact static matches do not create or write the
// feature; if a custom TryGetEndpoint returns non-empty route values, routing
// middleware still creates it. Each routing invocation clears stale route values
// from a reused context. Route-value keys are case-sensitive. MVC's from:"route"
// binding prefers an exact name, then falls back to a unique case-insensitive
// match. URL decoding follows existing HTTP request path semantics; routing does
// not decode again.
//
// # Custom data sources
//
// Custom IEndpointDataSource implementations must provide TryGetEndpoint for
// request-time single-endpoint lookup; routing middleware resolves every request
// through TryGetEndpoint and does not read Endpoints on the request path.
// Supplied paths are expected to be already normalized; TryGetEndpoint does not
// normalize the path again. The built-in TryGetEndpoint checks exact static paths
// first and then route patterns. Pattern matching is implemented only by the
// built-in data source, so custom data sources that need route patterns must
// implement their own matching. The semantics of Endpoints are
// implementation-defined: the built-in implementation returns its internal outer
// and nested route maps before ApplicationStarted for configuration and a
// two-level snapshot after ApplicationStarted. If the host does not register an
// IApplicationLifetime, the built-in implementation continues to return the
// internal maps. Implementations are not required to be safe for concurrent
// registration. All registrations must complete before serving traffic; after
// the endpoint table is no longer modified, concurrent read-only Endpoints
// enumeration and TryGetEndpoint lookups are supported. The default
// EndpointRouteBuilder relies on Endpoints returning a writable shared map
// during configuration; custom data sources that return a snapshot or nil
// require a matching custom IEndpointRouteBuilder.
//
// # Concurrency and lifecycle
//
// AddRouting is idempotent and registers the data source, route-pattern
// collection, and endpoint-aware context factory as singletons; middleware
// loggers are resolved from the host container and are not registered by
// AddRouting. Configure routing and register endpoints from a single goroutine
// before serving traffic and before ApplicationStarted.
// The endpoint data source does not support concurrent registration or mixed
// read/write access. After configuration is complete and the endpoint table is
// no longer modified, request-time endpoint lookup and read-only endpoint
// enumeration may run concurrently. Dynamic registration while serving traffic
// is not supported; a custom data source that supports it must provide its own
// synchronization. After ApplicationStarted, the built-in data source returns
// snapshots from Endpoints. Late MapGet, MapPost, MapPut, or MapDelete calls on
// the built-in EndpointRouteBuilder panic (fail fast), and
// IRoutePatternCollection.Add returns an error; neither updates the active route
// table. This fail-fast guarantee applies only to the built-in
// EndpointRouteBuilder and IRoutePatternCollection.Add; custom
// IEndpointRouteBuilder implementations that write directly to Endpoints must
// reject post-startup registration themselves. Mutating a built-in map retained
// before ApplicationStarted
// concurrently with lookups causes a data race and may terminate the process
// with a concurrent map writes runtime fatal error.
// Endpoint selection and execution are request-scoped; the endpoint feature is
// cleared by the built-in endpoint execution middleware after the handler task
// finishes. Handlers and endpoint filters can read it while executing; upstream
// middleware that resumes after next returns should not assume the endpoint is
// still set. Endpoint metadata Get methods return shallow slice copies, so stored
// values must not be mutated concurrently.
//
// # Core Objects
//
//	IEndpointRouteBuilder
//	EndpointRouteBuilder
//	Endpoint
//	DefaultEndpointHttpContext
//	DefaultHttpContextFactory
package routing
