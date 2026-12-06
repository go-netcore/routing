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
- `github.com/go-netcore/abs v1.0.2` 或兼容版本。
- `github.com/go-netcore/core v1.0.2` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.1` 或兼容版本。
- `github.com/go-netcore/http v1.0.1` 或兼容版本。
- `github.com/go-netcore/logging v1.0.1` 或兼容版本。
- 宿主必须创建应用构建器并传入包含路由服务的服务提供器。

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
	}, app)

	fmt.Printf("routing pipeline ready: %T\n", app.Build())
}
```

在完整宿主中，`AddRouting` 在服务配置阶段调用；`UseDefaultRouting` 必须早于安全、授权、CORS 等需要读取端点的中间件；`UseDefaultEndpoints` 最后安装端点执行中间件。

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
- 当前没有单元测试之外的性能基准；高基数路由表应另行评估查找和快照成本。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/routing)
- [指南](https://doc.go-netcore.net/cn/routing)
- [源码仓库](https://github.com/go-netcore/routing)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
