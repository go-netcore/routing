# GO-NETCORE 端点路由

[![Go Reference](https://pkg.go.dev/badge/github.com/go-netcore/routing.svg)](https://pkg.go.dev/github.com/go-netcore/routing)
[![Go 1.21+](https://img.shields.io/badge/Go-1.21%2B-00ADD8?logo=go&style=flat-square)](https://go.dev/dl/)
[![Apache-2.0 License](https://img.shields.io/badge/license-Apache--2.0-blue.svg?style=flat-square)](LICENSE)
[![Latest Tag](https://img.shields.io/github/v/tag/go-netcore/routing.svg?style=flat-square)](https://github.com/go-netcore/routing/tags)

<div align="left">

中文 | [English](README_EN.md)

</div>

`routing` 为 GO-NETCORE HTTP 处理管线提供端点路由。它保存端点、在路由中间件中按 HTTP 方法和路径选择端点、把选中的端点及路由值写入请求上下文，再由端点中间件统一执行处理器并清理请求状态。

模块实现 `github.com/go-netcore/abs/routing` 的契约，支持精确静态路径和最小可用路由模式；不监听端口、不解析 HTTP/HTTP/2 协议，也不提供主机匹配、出站路由生成或自动 `405` 响应。这些能力由宿主和协议模块负责。

## 使用要求

- Go 1.21 或更高版本。
- `github.com/go-netcore/abs v1.0.8` 或兼容版本。
- `github.com/go-netcore/core v1.0.8` 或兼容版本。
- `github.com/go-netcore/ginject v1.0.8` 或兼容版本。
- `github.com/go-netcore/http v1.0.6` 或兼容版本。
- `github.com/go-netcore/logging v1.0.6` 或兼容版本。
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
- `UseEndpoints`、`UseDefaultEndpoints` 必须位于管道最后。匹配到端点后，内置端点执行中间件直接执行端点处理器并返回，不调用 `next`；任何注册在其后的中间件都不会再处理该请求。
- 当前 `AuthenticationMiddleware` 不读取已选端点，因此 `UseAuthentication` 与 `UseRouting` 的先后不是代码强制约束；上述顺序是本项目推荐并已在示例中采用的顺序。硬性约束是 `UseRouting` 必须早于 `UseAuthorization`，且 `UseEndpoints` 必须最后。

## `enablelog` 与性能

`enablelog` 只控制端点在成功执行后是否输出 INFO 日志，不控制路由匹配、端点执行或失败日志。它对请求热路径有直接影响，生产环境和高吞吐场景应传 `false`。

- `false`：成功请求不会执行 `ILogger.IsEnabled(INFORMATION)` 检查，也不会格式化或写入成功日志；失败和取消请求仍会输出 ERROR。这是生产环境的建议值。
- `true`：每个成功请求都会增加日志级别判断、消息格式化和日志写入开销。同步日志、磁盘日志或高并发场景下，这会降低吞吐、增加尾延迟，并产生大量请求级日志。
- 关闭成功日志不会掩盖失败：端点错误、任务取消和处理器异常仍会通过 ERROR 日志报告。
- 只有需要临时排查请求执行情况或低流量观察时才建议启用 `true`，排障结束后应恢复为 `false`。

## 主要能力

- `AddRouting` 幂等注册 `IEndpointDataSource`、内部路由模式集合和端点感知的 `IHttpContextFactory`；中间件 logger 由宿主 DI 提供，`AddRouting` 不负责注册。
- `UseDefaultRouting` 使用 `EndpointRouteBuilder` 安装内置路由中间件。
- `UseRouting[TBuilder]` 使用自定义端点构建器安装同一内置路由中间件。
- `UseDefaultEndpoints`、`UseEndpoints[TBuilder]` 配置端点后安装内置端点执行中间件。
- `MapGet`、`MapPost`、`MapPut`、`MapDelete` 注册四种 HTTP 方法；包含 `{}` 的路径按路由模式注册。
- 内置端点数据源优先执行精确静态路径查找；未命中时按 HTTP 方法和首段静态值分桶匹配路由模式，并把参数值写入请求级 `IRouteValuesFeature`。
- 内置端点数据源的 `Endpoints()` 在 `ApplicationStarted` 之前返回内部路由表 map，在 `ApplicationStarted` 之后返回两级快照。通过内置 `EndpointRouteBuilder` 的 `MapGet`、`MapPost`、`MapPut`、`MapDelete` 注册端点必须在启动前由单线程完成；启动后调用会直接 panic（fail-fast），`IRoutePatternCollection.Add` 会返回错误。
- `DefaultEndpointHttpContext` 在请求上下文中创建或复用 `IEndpointFeature`。
- 端点处理成功、失败、取消、panic 或返回 nil 任务时，均通过 `Finally` 清除端点状态。

## 匹配规则

- 精确静态路径始终优先，使用 map 直接查找；未命中后再匹配路由模式。
- 空路径规范化为 `/`；缺少前导 `/` 时自动补上；尾部 `/` 会被移除。
- 精确静态路径按 HTTP 方法独立存储；通过内置 `EndpointRouteBuilder` 的 `Map*` 方法注册时，同一方法和规范化静态路径重复注册最后一次生效。MVC 的构建器不接受重复静态端点，会在配置期 panic。
- 路由模式重复注册或结构冲突在注册阶段报错，不会覆盖已有模式；精确静态路径可与模式共存。
- 路径字面量匹配和路由值键名区分大小写；不支持主机匹配。
- 默认 `EndpointRouteBuilder` 不提供 HEAD、OPTIONS、PATCH 的快捷方法；MVC 可注册 PATCH。不会自动生成 405 或 Allow 响应。

## 路由匹配模式

### 注册模式路由

通过 `MapGet`、`MapPost`、`MapPut`、`MapDelete` 注册的路径只要包含 `{}`，就会在配置阶段按路由模式解析和编译；不包含 `{}` 的路径继续走精确静态路由。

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

MVC 的 `AddGetWithUrl`、`AddPostWithUrl`、`AddPutWithUrl`、`AddPatchWithUrl`、`AddDeleteWithUrl` 也支持相同的模式语法。普通 MVC 控制器端点的最终路径由 `MapControllersRoute` 前缀、`AddGroup`、Controller 路由名和 `WithUrl` 路径依次拼接；`lower=true` 时只将 `AddGroup`、Controller 路由名和 `WithUrl` 中的静态段转为小写，`MapControllersRoute` 前缀不做小写转换，参数段和约束表达式保持原样。MVC 参数通过 `from:"route"` 标签绑定路由值，具体规则见下文“与 MVC 参数标签的关系”。

### 模板语法

支持的模板元素如下：

| 模板 | 语义 |
| --- | --- |
| `/api/orders` | 静态路径 |
| `/api/orders/{id}` | 必需参数，匹配一个非空路径段 |
| `/api/orders/{id?}` | 可选参数，缺失时不产生路由值 |
| `/api/orders/{id=1}` | 默认参数，缺失时写入默认值 `1` |
| `/api/files/{*path}` | 仅限尾部的通配符，匹配剩余零个或多个路径段 |

模板遵循以下规则：

- 空模板规范化为 `/`，缺少前导 `/` 时自动补上，尾部 `/` 会被移除。
- 模板不能包含查询串、片段或空段 `//`。
- 每个段只能是静态字面量或一个完整参数段；不支持 `items-{id}`、`{controller}-{action}` 等混合段。
- 参数名必须以 ASCII 字母或下划线开头，后续只能包含 ASCII 字母、数字和下划线；同一模板内不得重复。
- 可选参数、默认参数和通配符只能位于模板最后一段；通配符不能附加约束。
- 路径字面量匹配区分大小写；路由值键名与模板参数名完全一致，不做大小写归一化。

上述模板规则针对直接传入路由模块的模板文本。MVC 在拼接 `MapControllersRoute`、`AddGroup`、Controller 路由名和 `WithUrl` 时会先清理路径，因此连续 `/` 以及独立的 `.`、`..` 路径段会在模板解析前被折叠，不会以原始文本触发“空段”校验。使用 `..` 时应注意其可能跨越前一拼接段并改变最终路径。

### 内置约束

约束写在参数名之后，使用 `:约束名` 语法：

| 约束 | 规则 | 示例 |
| --- | --- | --- |
| `int` | 有符号十进制 64 位整数，使用 `strconv.ParseInt` 校验 | `/users/{id:int}` |
| `guid` | 使用 `github.com/go-netcore/core/guid` 的 `guid.TryParse` 校验 | `/users/{id:guid}` |
| `minlength(n)` / `maxlength(n)` | 按 Unicode 字符数校验最小或最大长度，`n` 必须是非负整数 | `/users/{name:minlength(2)}` |
| `regex(expr)` | 注册阶段编译一次，并对整个参数段做完整匹配 | `/users/{name:regex(^[a-z]+$)}` |

约束可以和可选、默认参数组合，例如 `/users/{id:int?}`、`/users/{id:int=1}`。默认值必须满足对应约束，否则在注册阶段失败；当前不支持一个参数附加多个约束。

约束不满足只表示当前候选路由不匹配，路由中间件会继续尝试同方法的其它候选；不会直接返回 `400`。没有任何候选命中时继续调用后续中间件，由宿主决定最终响应。

### 匹配顺序与冲突

- 精确静态路径始终优先，命中后直接使用 map 查询结果；未命中后才评估模式路由。
- 模式先按 HTTP 方法和首段静态值分桶，再在桶内比较优先级；首段不是静态字面量的模板使用空桶，在静态桶未命中后尝试。
- 桶内按段从左到右比较优先级：静态字面量 > 带约束的必需参数 > 无约束的必需参数 > 带约束的可选/默认参数 > 无约束的可选/默认参数 > 通配符。
- 优先级相同时，段数更少的模板优先；段数也相同时按注册顺序匹配。
- 同一方法下，规范化模板文本重复或结构签名相同（忽略参数名，比较静态段文本、段类型、约束文本及必选/可选/默认模式）的模板视为冲突，在注册阶段报错。例如 `/users/{id}` 与 `/users/{name}`、`/users/{id:int}` 与 `/users/{name:int}` 冲突，而 `/users/{id:int}` 与 `/users/{id:guid}` 可以共存。

### 读取路由值

模式匹配成功后，路由中间件把提取出的参数写入请求级 `IRouteValuesFeature`。该接口由包根直接定义，可从请求上下文读取：

```go
if feature, ok := ctx.Features().Get(core.TypeOf[routing.IRouteValuesFeature]()).(routing.IRouteValuesFeature); ok {
	values := feature.RouteValues().Get()
	id, exists := values["id"]
	_ = id
	_ = exists
}
```

路由值的具体行为：

- 必需参数匹配成功后写入对应键；可选参数缺失时该键不存在。
- 默认参数缺失时写入模板声明的默认值。
- 通配符始终写入参数键；没有剩余路径段时值为空字符串 `""`。
- 内置数据源在精确静态路径命中时不会创建或写入路由值 Feature；若自定义 `IEndpointDataSource.TryGetEndpoint` 返回非空路由值，路由中间件仍会创建该 Feature。
- 每次执行路由都会清理同一上下文复用的旧路由值，避免读取到上一请求的数据。
- 路由值参数名与模板声明一致并区分大小写；MVC 的 `from:"route"` 绑定优先精确名称，其次使用唯一的忽略大小写匹配。
- URL 解码沿用现有 HTTP 请求路径语义，路由层不重复解码。

### 与 MVC 参数标签的关系

路由模式只负责提取并发布路由值；MVC 控制器参数不会因为字段名与模板参数相同就自动绑定路由值，必须在结构体字段上显式声明 `from:"route"`。

```go
func (c *OrderController) Routing(routes mvc.IControllerRouteBuilder) {
	routes.AddGetWithUrl("/orders/{orderId:int}", c.GetOrder)
}

type OrderParams struct {
	OrderID int64  `json:"orderId" from:"route" required:"true"`
	Name    string `json:"name" from:"query"`
}
```

与路由模式相关的标签规则：

- `from:"route"` 将该字段的数据来源限定为当前请求的 `IRouteValuesFeature`；query、form 和 JSON body 中的同名字段不会作为该字段的最终值，JSON body 仍需能够正常解析。没有 `from:"route"` 的字段不会把同名路由参数作为数据来源。
- `from` 的值表示绑定来源，不是路由参数名。字段查找的路由参数名依次取自 `json` 标签名（忽略逗号后的选项，不能是 `-`）、`form` 标签名（忽略逗号后的选项，不能是 `-`），最后回退到 Go 字段名。例如 `json:"orderId"` 查找 `orderId`，`json:"-" form:"orderId"` 也查找 `orderId`，只有 `json:"-"` 时查找字段名 `ID`（精确未命中后可回退到唯一的忽略大小写匹配 `id`）。
- `json:"-"` 只表示 JSON 解析忽略该字段；与 `from:"route"` 同时使用时，字段仍会从路由值绑定，并避免 JSON body 中的同名字段覆盖路由值。
- 路由参数查找先按绑定名称精确匹配；未命中时，仅当存在唯一一个忽略大小写匹配的键时才使用它。模板参数名应尽量与字段映射名保持一致。
- 路由约束（`int`、`guid`、`minlength`、`maxlength`、`regex`）在路由匹配阶段执行。约束不满足时请求不会匹配到该端点，MVC 不会执行；路由匹配成功后，MVC 再将字符串路由值转换为字段类型，转换失败返回 `400`。
- `required:"true"` 在路由字段绑定后执行必填校验。可选参数 `{id?}` 缺失时不会写入路由值，会触发必填校验并返回 `400`；默认参数 `{id=1}` 缺失时会写入默认值 `1`，因此可以通过必填校验。

### 错误处理

- `MapGet`、`MapPost`、`MapPut`、`MapDelete` 以及 MVC `*WithUrl` 在配置阶段解析模板；非法语法、未知约束、无效正则、重复参数名、非法可选/默认/通配符位置和结构冲突会直接 panic。MVC 路径在解析前会先清理连续 `/` 以及独立的 `.`、`..` 路径段，这些输入不会以原始形式触发空段错误。
- 启动后调用 `MapGet`、`MapPost`、`MapPut`、`MapDelete` 会直接 panic；直接调用 `EndpointRouteBuilder.RoutePatterns()` 返回的 `IRoutePatternCollection.Add` 会返回明确错误，且都不会修改活动路由表。
- 请求期约束失败只表示候选不匹配，不会产生 `400`。
- 路由模块不会自动生成 `404`、`405` 或 `HEAD` 回退；未命中时交后续中间件处理。

## 自定义数据源

`IEndpointDataSource` 同时提供 `TryGetEndpoint(method, path)` 和 `Endpoints()`。路由中间件统一调用 `TryGetEndpoint` 选择端点，内置与自定义数据源走同一入口。传入的 `path` 必须已按路由规则规范化，`TryGetEndpoint` 不会再次规范化。内置实现的 `TryGetEndpoint` 先查精确静态路径，再尝试模式匹配；自定义数据源不会自动获得模式路由能力，如需模式匹配必须自行实现。`Endpoints()` 的返回语义由具体实现决定：内置实现在 `ApplicationStarted` 之前返回内部路由表 map，用于配置阶段注册；在 `ApplicationStarted` 之后返回两级快照；若宿主未注册 `IApplicationLifetime`，则始终返回内部 map。

`IEndpointDataSource` 不是并发安全的注册容器：所有路由注册必须在开始处理请求前以单线程完成，期间不得并发读取或修改路由表。配置完成且路由表不再修改后，请求期 `TryGetEndpoint` 查询和 `Endpoints()` 只读遍历可安全并发执行。

默认 `EndpointRouteBuilder` 依赖 `Endpoints()` 在配置阶段返回可写共享 map。若替换为 `Endpoints()` 返回快照或 nil 的自定义 `IEndpointDataSource`，应提供匹配的自定义 `IEndpointRouteBuilder`，不要直接复用默认构建器。

## 并发与生命周期

路由服务和端点注册必须在开始处理流量前由单线程完成，并且必须在 `ApplicationStarted` 之前完成。`IEndpointDataSource` 不支持并发注册、读写混用，也不支持在请求处理期间动态增删端点；配置完成后，请求期 `TryGetEndpoint` 只读查询和 `Endpoints()` 只读遍历可并发执行。自定义数据源如需支持运行期更新，必须自行实现同步机制。违反上述约束会产生数据竞争；内置实现直接操作 Go map，并发写入会触发运行时致命错误（`concurrent map writes`）。

`ApplicationStarted` 之后，内置数据源通过 `Endpoints()` 返回快照；此时再调用 `MapGet`、`MapPost`、`MapPut`、`MapDelete` 会直接 panic（fail-fast），`IRoutePatternCollection.Add` 会返回错误，均不会更新实际路由表。该 fail-fast 保护仅由内置 `EndpointRouteBuilder` 和 `IRoutePatternCollection.Add` 提供；自定义 `IEndpointRouteBuilder` 若直接向 `Endpoints()` 返回的 map 写入，必须自行拒绝启动后的注册。

请求上下文中的端点 Feature 和端点元数据集合保留各自的并发保护，但修改请求上下文里的端点仍属于单个请求的状态，不应跨请求共享同一个 `IHttpContext`。内置端点执行中间件只在 handler 任务结束后清除端点，handler 与 endpoint filter 执行期间可读取当前端点。认证、授权等通常位于端点执行中间件之前，应在调用 `next` 之前读取端点；它们从 `next` 恢复时端点已经被清除。处理器必须返回非 nil 任务；panic 和 nil 任务会转换为任务错误，同时保留清理语义。

端点元数据集合的 `Get` 返回切片副本，但其中元素本身不会被深拷贝。调用方不得并发修改由多个端点共享的元数据对象。

## 当前限制

- 路由模式是生产可用的最小实现，不支持复杂混合段（例如 `{controller}-{action}`）、单参数多约束、主机匹配、大小写不敏感路径匹配、出站路由生成或自动 `405`。
- 模式路由按“HTTP 方法 + 首段静态值”分桶，桶内按预计算优先级匹配；高基数未知前缀模式应独立评估查找成本。
- 自定义 `IEndpointDataSource` 如需模式匹配，必须自行实现匹配逻辑；内置私有模式匹配接口不对外部实现开放。
- 路由中间件只发布端点，不执行端点；端点执行职责由内置端点执行中间件承担。
- 内置端点数据源在 `ApplicationStarted` 之前返回内部 map，之后返回快照；未注册 `IApplicationLifetime` 时始终返回内部 map。
- 路由注册仅支持在 `ApplicationStarted` 之前完成；启动后调用内置 `EndpointRouteBuilder` 的 `MapGet`、`MapPost`、`MapPut`、`MapDelete` 会直接 panic，直接调用 `IRoutePatternCollection.Add` 会返回错误，且不会更新实际路由表。自定义 `IEndpointRouteBuilder` 直接写入 `Endpoints()` 返回的 map 时不会自动获得该保护。
- 默认 `EndpointRouteBuilder` 依赖配置阶段的 `Endpoints()` 返回可写共享 map；自定义数据源若返回快照或 nil，需要提供自定义 `IEndpointRouteBuilder`。
- 自定义数据源如需运行期更新，必须自行同步；框架不会为其内部 map 提供并发保护。
- 当前性能基准覆盖端点 Feature 的属性获取、设置和并行读取；未覆盖所有模式基数组合，发布前应按实际路由规模评估。

## 文档

- [API 参考](https://pkg.go.dev/github.com/go-netcore/routing)
- [指南](https://doc.go-netcore.net/cn/routing)
- [源码仓库](https://github.com/go-netcore/routing)

## 许可证

本项目使用 [Apache License 2.0](LICENSE)。
