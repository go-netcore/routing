# GO-NETCORE 端点路由

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/routing.svg)](https://pkg.go.dev/github.com/go-netcore/routing)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/routing.svg?style=flat-square)](https://github.com/go-netcore/routing/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`routing` 为 GO-NETCORE HTTP 处理管线提供端点路由。它保存端点、在路由中间件中按方法和精确静态路径选择端点、把选中的端点写入请求上下文，再由端点中间件统一执行处理器并清理请求状态。

模块实现 `github.com/go-netcore/abs/routing` 的契约，但不监听端口、不解析 HTTP/HTTP/2 协议，也不提供路由参数、约束、通配符或自动 `405` 响应。这些能力由宿主和协议模块负责。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.4` 或兼容版本。
- `github.com/go-netcore/core v1.0.4` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.3` 或兼容版本。
- `github.com/go-netcore/http v1.0.2` 或兼容版本。
- `github.com/go-netcore/logging v1.0.2` 或兼容版本。
- 宿主必须创建应用构建器并传入包含路由服务的服务提供器。

## v1.0.2 升级说明

`v1.0.2` 按项目所有者的特殊发布决定引入了源码不兼容变更：`UseDefaultEndpoints` 和 `UseEndpoints` 增加 `enablelog` 参数，`EndpointMiddleware.Ctor_` 增加 `enable` 参数。从 `v1.0.1` 升级时，必须同步修改端点注册调用：

```go
// v1.0.1
routing.UseDefaultEndpoints(configure, app)

// v1.0.2
routing.UseDefaultEndpoints(configure, false, app)
```

该版本不提供旧签名兼容层；生产环境通常将 `enablelog` 设为 `false`。

## 安装

```bash
go get github.com/go-netcore/routing@latest
```

## 快速开始

下面的程序注册路由服务、构建处理管线并配置端点。它验证管线可以成功构建，但不会启动服务器：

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

> **重要提示：管道顺序与日志开销**
>
> 在完整宿主中，`AddRouting` 在服务配置阶段调用；`UseDefaultRouting` 必须早于授权和任何需要读取已选端点的中间件；`UseDefaultEndpoints` 必须作为管道的最后一个中间件安装。`enablelog` 只控制成功请求的 INFO 日志，失败和取消日志始终输出；生产环境通常传 `false`。

## 中间件顺序

使用安全中间件时，推荐按以下顺序安装：

```text
UseAuthentication
    ↓
UseRouting / UseDefaultRouting
    ↓
UseAuthorization
    ↓
UseEndpoints / UseDefaultEndpoints
```

- `UseRouting`、`UseDefaultRouting` 必须在 `UseAuthorization` 之前。授权中间件从请求上下文读取 `GetEndPoint()`；如果端点尚未选出，当前实现会把请求视为没有授权元数据并直接放行，导致受保护端点绕过授权。
- `UseRouting`、`UseDefaultRouting` 必须早于 CORS、端点筛选等所有需要读取已选端点的中间件。
- `UseEndpoints`、`UseDefaultEndpoints` 必须位于管道最后。匹配到端点后，`EndpointMiddleware` 直接执行端点处理器并返回，不调用 `next`；任何注册在其后的中间件都不会再处理该请求。
- 当前 `AuthenticationMiddleware` 不读取已选端点，因此 `UseAuthentication` 与 `UseRouting` 的先后不是代码强制约束；上述顺序是本项目推荐并已在示例中采用的顺序。硬性约束是 `UseRouting` 必须早于 `UseAuthorization`，且 `UseEndpoints` 必须最后。

## `enablelog` 与性能

`enablelog` 只控制端点在成功执行后是否输出 INFO 日志，不控制路由匹配、端点执行或失败日志。它对请求热路径有直接影响，生产环境和高吞吐场景应传 `false`。

- `false`：成功请求不会执行 `ILogger.IsEnabled(INFORMATION)` 检查，也不会格式化或写入成功日志；失败和取消请求仍会输出 ERROR。这是生产环境的建议值。
- `true`：每个成功请求都会增加日志级别判断、消息格式化和日志写入开销。同步日志、磁盘日志或高并发场景下，这会降低吞吐、增加尾延迟，并产生大量请求级日志。
- 关闭成功日志不会掩盖失败：端点错误、任务取消和处理器异常仍会通过 ERROR 日志报告。
- 只有需要临时排查请求执行情况或低流量观察时才建议启用 `true`，排障结束后应恢复为 `false`。

## 主要能力

- `AddRouting` 幂等注册 `IEndpointDataSource`、端点感知的 `IHttpContextFactory` 和两个中间件 logger。
- `UseDefaultRouting` 使用 `EndpointRouteBuilder` 安装 `EndpointRoutingMiddleware`。
- `UseRouting[TBuilder]` 使用自定义端点构建器安装同一路由中间件。
- `UseDefaultEndpoints`、`UseEndpoints[TBuilder]` 配置端点后安装 `EndpointMiddleware`。
- `MapGet`、`MapPost`、`MapPut`、`MapDelete` 注册四种 HTTP 方法。
- `EndpointDataSource.Endpoints` 返回独立的两级 map 快照；并发注册和读取由读写锁保护。
- `DefaultEndpointHttpContext` 在请求上下文中创建或复用 `IEndpointFeature`。
- 端点处理成功、失败、取消、panic 或返回 nil 任务时，均通过 `Finally` 清除端点状态。

## 匹配规则

- 只匹配精确静态路径，区分 HTTP 方法。
- 空路径规范化为 `/`；缺少前导 `/` 时自动补上；尾部 `/` 会被移除。
- 同一方法和规范化路径重复注册时，最后一次注册生效。
- GET 与 POST 等不同方法的路由表相互独立。
- 不支持路由参数、约束、通配符、优先级、大小写不敏感匹配或主机匹配。
- 不支持 HEAD、OPTIONS、PATCH，也不自动生成 405 或 Allow 响应。

## 自定义数据源

自定义 `IEndpointDataSource` 可以实现 `IEndpointDataSourceLookup`，让路由中间件直接执行单端点查找。未实现该接口时，路由中间件会调用 `Endpoints()` 并读取方法对应的路径映射。

无论采用哪种方式，数据源都必须保证返回的快照在读取期间不被并发修改；不能返回一个仍由数据源内部 goroutine 修改的 map。

## 并发与生命周期

路由服务和端点注册应在开始处理流量前完成。数据源、端点 Feature 和元数据集合支持并发读写，但修改请求上下文里的端点仍属于单个请求的状态，不应跨请求共享同一个 `IHttpContext`。

`EndpointMiddleware` 只在 handler 任务结束后清除端点；handler 执行期间认证、授权等下游逻辑仍可读取当前端点。处理器必须返回非 nil 任务；panic 和 nil 任务会转换为任务错误，同时保留清理语义。

`EndpointMetadataCollection.Get` 返回切片副本，但其中元素本身不会被深拷贝。调用方不得并发修改由多个端点共享的元数据对象。

## 当前限制

- `RoutePattern` 是公开占位类型，不参与当前精确路径匹配，也不是完整的 ASP.NET 风格路由模式实现。
- 路由中间件只发布端点，不执行端点；端点执行职责固定由 `EndpointMiddleware` 承担。
- 自定义数据源的 `Endpoints()` 快照契约由实现者负责；框架无法修复返回内部可变 map 的实现。
- 当前性能基准覆盖 `EndpointFeature` 的属性获取、设置和并行读取；高基数路由表仍应另行评估查找和快照成本。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/routing)
- [指南](https://doc.go-netcore.net/cn/routing)
- [源码仓库](https://github.com/go-netcore/routing)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
