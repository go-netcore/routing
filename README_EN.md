# GO-NETCORE Endpoint Routing

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/routing.svg)](https://pkg.go.dev/github.com/go-netcore/routing)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/routing.svg?style=flat-square)](https://github.com/go-netcore/routing/tags)

<div align="left">

[中文](README.md) | English

</div>

`routing` provides endpoint routing for the GO-NETCORE HTTP pipeline. It stores endpoints, selects an endpoint by HTTP method and path in routing middleware, publishes the selected endpoint and route values on the request context, and executes the handler in endpoint middleware while clearing request state.

The module implements the contracts in `github.com/go-netcore/abs/routing` and supports exact static paths plus a minimal route-pattern implementation. It does not listen on TCP, parse HTTP or HTTP/2, or provide host matching, outbound link generation, or automatic `405` responses. Hosts and protocol modules provide those capabilities.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.9` or a compatible version.
- `github.com/go-netcore/core v1.0.8` or a compatible version.
- `github.com/go-netcore/ginject v1.0.8` or a compatible version.
- `github.com/go-netcore/http v1.0.7` or a compatible version.
- `github.com/go-netcore/logging v1.0.6` or a compatible version.
- A host that creates an application builder with a service provider containing the routing services.

## Installation

```bash
go get github.com/go-netcore/routing@latest
```

## Quick Start

The following program registers routing services, builds the HTTP pipeline, and configures one endpoint. It verifies that the pipeline builds, but it does not start a server:

```go
package main

import (
	"fmt"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	netcorehttp "github.com/go-netcore/http"
	"github.com/go-netcore/routing"
)

func main() {
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
	routing.AddRouting(services)

	var app abshttp.IApplicationBuilder = core.New[*netcorehttp.ApplicationBuilder](services.BuildServiceProvider())
	app = routing.UseDefaultRouting(app)
	routing.UseDefaultEndpoints(func(endpoints routing.IEndpointRouteBuilder) {
		endpoints.MapGet("/health", func(ctx abshttp.IHttpContext) threading.Task {
			return ctx.Response().WriteAsync("ok", "text/plain; charset=utf-8", "utf-8", nil)
		})
	}, false, app)

	fmt.Printf("routing pipeline ready: %T\n", app.Build())
}
```

> **Important: pipeline order and logging overhead**
>
> In a complete host, call `AddRouting` during service configuration. `UseDefaultRouting` must run before authorization and any middleware that reads the selected endpoint. `UseDefaultEndpoints` must be installed as the final middleware in the pipeline. `enablelog` controls only successful endpoint INFORMATION logs; failure and cancellation logs are always emitted. Production hosts normally pass `false`.

## Middleware Order

When security middleware is used, install the middleware in this recommended order:

```text
UseAuthentication
    ↓
UseRouting / UseDefaultRouting
    ↓
UseAuthorization
    ↓
UseEndpoints / UseDefaultEndpoints
```

- `UseRouting` and `UseDefaultRouting` must run before `UseAuthorization`. The authorization middleware reads `GetEndPoint()` from the request context; if routing has not selected an endpoint, the current implementation treats the request as having no authorization metadata and allows it through, bypassing authorization for protected endpoints.
- `UseRouting` and `UseDefaultRouting` must run before CORS, endpoint filtering, or any other middleware that reads the selected endpoint.
- `UseEndpoints` and `UseDefaultEndpoints` must be last. After an endpoint matches, the built-in endpoint execution middleware executes the endpoint handler and returns without calling `next`, so no middleware registered after it can process that request.
- The current `AuthenticationMiddleware` does not read the selected endpoint, so the relative order of `UseAuthentication` and `UseRouting` is not enforced by the code. The order above is the project recommendation and matches the maintained example. The hard constraints are that `UseRouting` precedes `UseAuthorization` and `UseEndpoints` is last.

## `enablelog` and Performance

`enablelog` controls only the INFORMATION log emitted after a successful endpoint execution. It does not control route matching, endpoint execution, or failure logging. It is on the request hot path, so production and high-throughput workloads should pass `false`.

- `false`: successful requests skip the `ILogger.IsEnabled(INFORMATION)` check and do not format or write a success log; failed and canceled requests still emit ERROR logs. This is the recommended production setting.
- `true`: every successful request incurs a log-level check, message formatting, and log output. With synchronous output, disk-backed logging, or high concurrency, this can reduce throughput, increase tail latency, and generate a large volume of request-level logs.
- Disabling success logs does not hide failures: endpoint errors, task cancellation, and handler panics are still reported as ERROR logs.
- Enable `true` only for temporary request-level diagnostics or low-traffic observation, then restore `false` after troubleshooting.

## Capabilities

- `AddRouting` idempotently registers `IEndpointDataSource`, the internal route-pattern collection, and an endpoint-aware `IHttpContextFactory`; middleware loggers are host-provided and are not registered by `AddRouting`.
- `UseDefaultRouting` installs the built-in routing middleware with `EndpointRouteBuilder`.
- `UseRouting[TBuilder]` installs the same built-in routing middleware with a custom endpoint builder.
- `UseDefaultEndpoints` and `UseEndpoints[TBuilder]` configure endpoints and install the built-in endpoint execution middleware.
- `MapGet`, `MapPost`, `MapPut`, and `MapDelete` register four HTTP methods; paths containing `{}` are registered as route patterns.
- The built-in endpoint data source checks exact static paths first, then matches route patterns bucketed by HTTP method and first literal segment, publishing parameter values through the request-scoped `IRouteValuesFeature`.
- The built-in endpoint data source returns its internal route map from `Endpoints()` before `ApplicationStarted` and a two-level snapshot after `ApplicationStarted`. Endpoint registration through the built-in `EndpointRouteBuilder` methods (`MapGet`, `MapPost`, `MapPut`, `MapDelete`) must be completed by a single goroutine before startup; calls after startup panic (fail fast), while `IRoutePatternCollection.Add` returns an error.
- `DefaultEndpointHttpContext` creates or reuses `IEndpointFeature` on the request context.
- Endpoint state is cleared through `Finally` after success, failure, cancellation, panic, or a nil handler task.

## Matching Rules

- Exact static paths always take precedence and use direct map lookup; route patterns are evaluated only after an exact miss.
- An empty path becomes `/`; a missing leading slash is added; trailing slashes are removed.
- Exact static paths are stored independently per HTTP method; registration through the built-in `EndpointRouteBuilder` `Map*` methods uses last-registration-wins for the same method and normalized static path. MVC's builder rejects duplicate static endpoints during configuration.
- Duplicate route patterns and structural conflicts fail during registration instead of replacing an existing pattern; exact static paths may coexist with patterns.
- Path literals and route-value keys are case-sensitive; host matching is not supported.
- The default `EndpointRouteBuilder` does not expose convenience methods for HEAD, OPTIONS, or PATCH; MVC can register PATCH endpoints. No automatic 405 or Allow response is generated.

## Route Patterns and Values

### Registering Pattern Routes

Paths registered through `MapGet`, `MapPost`, `MapPut`, and `MapDelete` that contain `{}` are parsed and compiled as route patterns during configuration. Paths without `{}` continue to use exact static lookup.

```go
routing.UseDefaultEndpoints(func(endpoints routing.IEndpointRouteBuilder) {
	endpoints.MapGet("/users/{id:int}", func(ctx abshttp.IHttpContext) threading.Task {
		return ctx.Response().WriteAsync("user", "text/plain; charset=utf-8", "utf-8", nil)
	})
	endpoints.MapGet("/users/{id:int}/files/{*path}", func(ctx abshttp.IHttpContext) threading.Task {
		return ctx.Response().WriteAsync("file", "text/plain; charset=utf-8", "utf-8", nil)
	})
}, false, app)
```

MVC's `AddGetWithUrl`, `AddPostWithUrl`, `AddPutWithUrl`, `AddPatchWithUrl`, and `AddDeleteWithUrl` accept the same pattern syntax. For ordinary MVC controller endpoints, the final path joins the `MapControllersRoute` prefix, `AddGroup` prefix, controller route name, and `WithUrl` path in that order. When `lower=true`, only static segments from `AddGroup`, the controller route name, and `WithUrl` are lowercased; the `MapControllersRoute` prefix is not lowercased, and parameter segments and constraint expressions keep their original case. MVC parameters bind matched route values through `from:"route"`; see "Relationship with MVC Parameter Tags" below for details.

### Template Syntax

The supported template elements are:

| Template | Meaning |
| --- | --- |
| `/api/orders` | Static path |
| `/api/orders/{id}` | Required parameter matching one non-empty segment |
| `/api/orders/{id?}` | Optional parameter omitted when absent |
| `/api/orders/{id=1}` | Default parameter written as `1` when absent |
| `/api/files/{*path}` | Trailing catch-all matching zero or more remaining segments |

Templates follow these rules:

- An empty template becomes `/`; a missing leading `/` is added; trailing `/` characters are removed.
- A template must not contain a query string, fragment, or empty segment `//`.
- Every segment must be either a static literal or one complete parameter segment. Mixed segments such as `items-{id}` or `{controller}-{action}` are not supported.
- Parameter names must start with an ASCII letter or underscore and may continue with ASCII letters, digits, or underscores. A parameter name may not be repeated within one template.
- Optional parameters, default parameters, and catch-alls must be the final segment. Catch-all parameters cannot have constraints.
- Literal matching is case-sensitive. Route-value keys preserve the exact parameter name without case normalization.

The template rules above apply to template text passed directly to the routing module. MVC cleans the joined route path before template parsing, so repeated `/` separators and standalone `.` or `..` segments are collapsed instead of triggering an empty-segment error in their original form. Avoid `..` unless intentionally traversing out of an earlier joined segment.

### Built-in Constraints

Constraints follow the parameter name with the `:constraint` syntax:

| Constraint | Rule | Example |
| --- | --- | --- |
| `int` | Signed base-10 64-bit integer validated with `strconv.ParseInt` | `/users/{id:int}` |
| `guid` | Validated with `guid.TryParse` from `github.com/go-netcore/core/guid` | `/users/{id:guid}` |
| `minlength(n)` / `maxlength(n)` | Minimum or maximum length measured in Unicode code points (runes); `n` must be a non-negative integer | `/users/{name:minlength(2)}` |
| `regex(expr)` | Compiled once during registration and implicitly anchored to the whole segment as `^(?:expr)$` | `/users/{name:regex(^[a-z]+$)}` |

Constraints combine with optional and default syntax, for example `/users/{id:int?}` and `/users/{id:int=5}`. A default value must satisfy its constraint or registration fails. Multiple constraints on one parameter are not supported.

A failed constraint rejects only that candidate; routing continues trying other patterns for the same HTTP method and does not return `400`. If no candidate matches, routing continues to the next middleware and the host decides the final response.

### Precedence and Conflicts

- Exact static paths always take precedence and use direct map lookup; route patterns are evaluated only after an exact miss.
- Patterns are bucketed by HTTP method and the first literal segment. Templates whose first segment is not a literal use the empty bucket, which is tried after the matching literal bucket misses.
- Within a bucket, segments are compared from left to right using this precedence: literal segment > constrained required parameter > unconstrained required parameter > constrained optional/default parameter > unconstrained optional/default parameter > catch-all.
- When priorities are equal, the template with fewer segments wins; if the segment count is also equal, registration order is used.
- Under the same HTTP method, a duplicate normalized template or the same structural signature fails at registration. The structural signature compares literal segment text, segment kinds, constraint text, and required/optional/default mode while ignoring parameter names. For example, `/users/{id}` conflicts with `/users/{name}`, and `/users/{id:int}` conflicts with `/users/{name:int}`, while `/users/{id:int}` and `/users/{id:guid}` can coexist.

### Reading Route Values

When a pattern matches, routing middleware stores the extracted values in the request-scoped `IRouteValuesFeature`. The interface is defined directly by the package root, so handlers can read it from the request context:

```go
if feature, ok := ctx.Features().Get(core.TypeOf[routing.IRouteValuesFeature]()).(routing.IRouteValuesFeature); ok {
	values := feature.RouteValues().Get()
	id, exists := values["id"]
	_ = id
	_ = exists
}
```

Route-value behavior:

- Required parameters write their key after a successful match; an absent optional parameter has no key.
- A missing default parameter writes the default value declared by the template.
- A catch-all always writes its key; when no path segments remain, the value is the empty string `""`.
- The built-in data source does not create or write the route-values feature for an exact static match; if a custom `IEndpointDataSource.TryGetEndpoint` returns non-empty route values, routing middleware still creates the feature.
- Each routing invocation clears stale route values on a reused context so a request cannot observe prior values.
- Route-value keys follow the template parameter names and are case-sensitive. MVC's `from:"route"` binding prefers an exact name, then falls back to a unique case-insensitive match.
- URL decoding follows existing HTTP request path semantics; routing does not decode the path again.

### Relationship with MVC Parameter Tags

Route patterns only extract and publish route values. MVC controller parameters do not automatically bind a route value just because a field has the same name as a template parameter; the field must explicitly declare `from:"route"`.

```go
func (c *OrderController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGetWithUrl("/orders/{orderId:int}", c.GetOrder)
}

type OrderParams struct {
	OrderID int64  `json:"orderId" from:"route" required:"true"`
	Name    string `json:"name" from:"query"`
}
```

Tag rules related to route patterns:

- `from:"route"` limits the field's data source to the current request's `IRouteValuesFeature`. Same-named query, form, and JSON body fields are not used as the field's final value, while the JSON body must still parse successfully. Fields without `from:"route"` do not treat same-named route parameters as a binding source.
- The value of `from` is the binding source, not the route parameter name. The route lookup name is resolved in this order: the `json` tag name (ignoring options after a comma and excluding `-`), the `form` tag name (ignoring options after a comma and excluding `-`), then the Go field name. For example, `json:"orderId"` looks up `orderId`, `json:"-" form:"orderId"` also looks up `orderId`, and `json:"-"` alone looks up the field name `ID` (falling back to a unique case-insensitive match such as `id` when the exact key is absent).
- `json:"-"` only excludes the field from JSON decoding. When combined with `from:"route"`, the field is still bound from route values, and a same-named JSON body field cannot override it.
- Route-value lookup first uses an exact name match. If that misses, it uses a case-insensitive match only when exactly one key matches. Template parameter names should match the field mapping names whenever possible.
- Route constraints (`int`, `guid`, `minlength`, `maxlength`, and `regex`) run during route matching. A failed constraint means the endpoint is not selected and MVC does not run. After a pattern matches, MVC converts the string route value to the field type; conversion failure returns `400`.
- `required:"true"` is validated after route fields are bound. An absent optional parameter (`{id?}`) writes no route value and therefore fails the required check with `400`; an absent default parameter (`{id=1}`) writes the default value `1` and can satisfy the required check.

### Error Handling

- `MapGet`, `MapPost`, `MapPut`, `MapDelete`, and MVC `*WithUrl` methods parse templates during configuration. Invalid syntax, unknown constraints, invalid regular expressions, duplicate parameter names, misplaced optional/default/catch-all segments, and structural conflicts panic. MVC cleans repeated `/` separators and standalone `.` or `..` segments from the joined path before parsing, so those inputs do not trigger empty-segment errors in their original form.
- Calling `MapGet`, `MapPost`, `MapPut`, or `MapDelete` after startup panics; calling `IRoutePatternCollection.Add` returned by `EndpointRouteBuilder.RoutePatterns()` directly returns a non-nil error. Neither updates the active route table.
- Constraint failure at request time only rejects a candidate and never produces a `400`.
- Routing does not generate fallback `404`, `405`, or `HEAD` responses; an unmatched request continues to subsequent middleware.

## Custom Data Sources

`IEndpointDataSource` provides both `TryGetEndpoint(method, path)` and `Endpoints()`. Routing middleware resolves every request by calling `TryGetEndpoint`, using the same entry point for built-in and custom data sources. The supplied path must already be normalized according to routing rules, and `TryGetEndpoint` does not normalize it again. The built-in `TryGetEndpoint` checks exact static paths first and then route patterns; custom data sources do not gain pattern routing automatically and must implement their own matching when needed. The semantics of `Endpoints()` are implementation-defined: the built-in implementation returns its internal route map before `ApplicationStarted` for configuration-time registration, returns a two-level snapshot after `ApplicationStarted`, and always returns the internal map when the host does not register `IApplicationLifetime`.

`IEndpointDataSource` is not safe for concurrent registration: all routes must be registered by a single goroutine before serving traffic, without concurrent reads or writes during registration. Once configuration is complete and the endpoint table is no longer modified, request-time `TryGetEndpoint` lookups and read-only `Endpoints()` enumeration may run concurrently.

The default `EndpointRouteBuilder` relies on `Endpoints()` returning a writable shared map during configuration. If a custom `IEndpointDataSource` returns a snapshot or nil from `Endpoints()`, provide a matching custom `IEndpointRouteBuilder` instead of reusing the default builder.

## Concurrency and Lifecycle

Routing services and endpoint registration must be completed by a single goroutine before serving traffic and before `ApplicationStarted`. `IEndpointDataSource` does not support concurrent registration, mixed read/write access, or dynamic endpoint updates while serving requests. After configuration, request-time `TryGetEndpoint` lookups and read-only `Endpoints()` enumeration may run concurrently. A custom data source that supports runtime updates must provide its own synchronization. Violating these constraints causes data races; because the built-in implementation uses plain Go maps, concurrent writes can terminate the process with a fatal `concurrent map writes` runtime error.

After `ApplicationStarted`, the built-in data source returns a snapshot from `Endpoints()`; calling the built-in `EndpointRouteBuilder` methods `MapGet`, `MapPost`, `MapPut`, or `MapDelete` panics (fail fast), and `IRoutePatternCollection.Add` returns an error without updating the actual route table. This fail-fast guarantee applies only to the built-in `EndpointRouteBuilder` methods and `IRoutePatternCollection.Add`; custom `IEndpointRouteBuilder` implementations that write directly to the map returned by `Endpoints()` must reject post-startup registration themselves.

Endpoint features in the request context and the endpoint metadata collection retain their own synchronization, but endpoint state in an `IHttpContext` is request-scoped and must not be shared across requests. The built-in endpoint execution middleware clears the endpoint only after the handler task finishes, so handlers and endpoint filters can inspect it while running. Authentication and authorization middleware normally run before the endpoint execution middleware and should read the endpoint before calling `next`; the endpoint has already been cleared when they resume after `next` returns. Handlers must return a non-nil task. A panic or nil task is converted to a task error while preserving cleanup.

The endpoint metadata collection's `Get` returns a slice copy, but its elements are not deep-copied. Callers must not concurrently mutate metadata values shared by endpoints.

## Current Limitations

- Route patterns are a minimal production implementation and do not support mixed segments such as `{controller}-{action}`, multiple constraints per parameter, host matching, case-insensitive path matching, outbound link generation, or automatic `405` responses.
- Pattern routing is bucketed by HTTP method and first literal segment, with candidates ranked inside each bucket; evaluate lookup cost separately for high-cardinality unknown-prefix patterns.
- Custom `IEndpointDataSource` implementations that need pattern matching must implement their own matching; the built-in private matcher is not exposed to external implementations.
- Routing middleware only publishes an endpoint; the built-in endpoint execution middleware is solely responsible for executing it.
- The built-in endpoint data source returns its internal map from `Endpoints()` before `ApplicationStarted` and a snapshot afterward; it always returns the internal map when `IApplicationLifetime` is not registered.
- Route registration is supported only before `ApplicationStarted`; calling the built-in `EndpointRouteBuilder` methods `MapGet`, `MapPost`, `MapPut`, or `MapDelete` after startup panics, and calling `IRoutePatternCollection.Add` directly returns an error without updating the actual route table. Custom `IEndpointRouteBuilder` implementations that write directly to the map returned by `Endpoints()` do not gain this protection automatically.
- The default `EndpointRouteBuilder` relies on a writable shared map from `Endpoints()` during configuration; a custom data source that returns a snapshot or nil requires a custom `IEndpointRouteBuilder`.
- A custom data source must provide synchronization for runtime updates; the framework does not protect its internal map.
- Current benchmarks cover endpoint feature property get, set, and parallel reads; they do not cover every pattern cardinality, so evaluate lookup cost for the intended route table before release.

## Documentation

- [API reference](https://pkg.go.dev/github.com/go-netcore/routing)
- [Guide](https://doc.go-netcore.net/en/routing)
- [Source repository](https://github.com/go-netcore/routing)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
