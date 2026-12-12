# GO-NETCORE Endpoint Routing

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/routing.svg)](https://pkg.go.dev/github.com/go-netcore/routing)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/routing.svg?style=flat-square)](https://github.com/go-netcore/routing/tags)

<div align="left">

[中文](README.md) | English

</div>

`routing` provides endpoint routing for the GO-NETCORE HTTP pipeline. It stores endpoints, selects an endpoint by HTTP method and exact static path in routing middleware, publishes the selection on the request context, and executes the handler in endpoint middleware while clearing request state.

The module implements the contracts in `github.com/go-netcore/abs/routing`, but it does not listen on TCP, parse HTTP or HTTP/2, or provide route parameters, constraints, wildcards, or automatic `405` responses. Hosts and protocol modules provide those capabilities.

## Requirements

- Go 1.21 or later.
- `github.com/go-netcore/abs v1.0.4` or a compatible version.
- `github.com/go-netcore/core v1.0.4` or a compatible version.
- `github.com/go-netcore/ginject v1.0.3` or a compatible version.
- `github.com/go-netcore/http v1.0.2` or a compatible version.
- `github.com/go-netcore/logging v1.0.2` or a compatible version.
- A host that creates an application builder with a service provider containing the routing services.

## v1.0.2 Upgrade Note

As a special release decision by the project owner, `v1.0.2` contains source-incompatible changes: `UseDefaultEndpoints` and `UseEndpoints` gain an `enablelog` argument, and `EndpointMiddleware.Ctor_` gains an `enable` argument. Callers upgrading from `v1.0.1` must update endpoint registration:

```go
// v1.0.1
routing.UseDefaultEndpoints(configure, app)

// v1.0.2
routing.UseDefaultEndpoints(configure, false, app)
```

This release does not provide a compatibility wrapper for the old signatures. Production hosts normally pass `false` for `enablelog`.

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

	var app abshttp.IApplicationBuilder = core.New[*netcorehttp.ApplicationBuilder](services.BuildServiceProvider(nil))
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
- `UseEndpoints` and `UseDefaultEndpoints` must be last. After an endpoint matches, `EndpointMiddleware` executes the endpoint handler and returns without calling `next`, so no middleware registered after it can process that request.
- The current `AuthenticationMiddleware` does not read the selected endpoint, so the relative order of `UseAuthentication` and `UseRouting` is not enforced by the code. The order above is the project recommendation and matches the maintained example. The hard constraints are that `UseRouting` precedes `UseAuthorization` and `UseEndpoints` is last.

## `enablelog` and Performance

`enablelog` controls only the INFORMATION log emitted after a successful endpoint execution. It does not control route matching, endpoint execution, or failure logging. It is on the request hot path, so production and high-throughput workloads should pass `false`.

- `false`: successful requests skip the `ILogger.IsEnabled(INFORMATION)` check and do not format or write a success log; failed and canceled requests still emit ERROR logs. This is the recommended production setting.
- `true`: every successful request incurs a log-level check, message formatting, and log output. With synchronous output, disk-backed logging, or high concurrency, this can reduce throughput, increase tail latency, and generate a large volume of request-level logs.
- Disabling success logs does not hide failures: endpoint errors, task cancellation, and handler panics are still reported as ERROR logs.
- Enable `true` only for temporary request-level diagnostics or low-traffic observation, then restore `false` after troubleshooting.

## Capabilities

- `AddRouting` idempotently registers `IEndpointDataSource`, an endpoint-aware `IHttpContextFactory`, and loggers for both middleware components.
- `UseDefaultRouting` installs `EndpointRoutingMiddleware` with the built-in `EndpointRouteBuilder`.
- `UseRouting[TBuilder]` installs the same middleware with a custom endpoint builder.
- `UseDefaultEndpoints` and `UseEndpoints[TBuilder]` configure endpoints and install `EndpointMiddleware`.
- `MapGet`, `MapPost`, `MapPut`, and `MapDelete` register four HTTP methods.
- `EndpointDataSource.Endpoints` returns an independent two-level map snapshot; a read/write lock protects concurrent registration and lookup.
- `DefaultEndpointHttpContext` creates or reuses `IEndpointFeature` on the request context.
- Endpoint state is cleared through `Finally` after success, failure, cancellation, panic, or a nil handler task.

## Matching Rules

- Only exact static paths are matched, with HTTP methods kept separate.
- An empty path becomes `/`; a missing leading slash is added; trailing slashes are removed.
- The last registration wins for the same method and normalized path.
- GET and POST use independent route tables.
- Route parameters, constraints, wildcards, precedence, case-insensitive matching, and host matching are not supported.
- HEAD, OPTIONS, and PATCH are not supported, and no automatic 405 or Allow response is generated.

## Custom Data Sources

A custom `IEndpointDataSource` may implement `IEndpointDataSourceLookup` for direct single-endpoint lookup. Otherwise, routing calls `Endpoints()` and reads the method-specific path map from the returned snapshot.

Either implementation must ensure that the returned snapshot is not mutated concurrently; a data source must not expose a map that its own goroutines continue to modify.

## Concurrency and Lifecycle

Configure routing and register endpoints before serving traffic. The data source, endpoint feature, and metadata collection are safe for concurrent reads and writes, but endpoint state in an `IHttpContext` is request-scoped and must not be shared across requests.

`EndpointMiddleware` clears the endpoint only after the handler task finishes, so downstream authentication and authorization middleware can inspect it while the handler runs. Handlers must return a non-nil task. A panic or nil task is converted to a task error while preserving cleanup.

`EndpointMetadataCollection.Get` returns a slice copy, but its elements are not deep-copied. Callers must not concurrently mutate metadata values shared by endpoints.

## Current Limitations

- `RoutePattern` is a public placeholder type. It is not used by exact-path matching and is not a complete ASP.NET-style route pattern implementation.
- Routing middleware only publishes an endpoint; `EndpointMiddleware` is the sole endpoint execution component.
- A custom data source owns its `Endpoints()` snapshot contract; the framework cannot repair an implementation that returns a live internal map.
- Current benchmarks cover `EndpointFeature` property get, set, and parallel reads; high-cardinality route tables still need separate lookup and snapshot-cost evaluation.

## Documentation

- [API reference](https://pkg.go.dev/github.com/go-netcore/routing)
- [Guide](https://doc.go-netcore.net/en/routing)
- [Source repository](https://github.com/go-netcore/routing)

## License

This project is licensed under the [Apache License 2.0](LICENSE).
