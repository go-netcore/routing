// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync/atomic"

	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
)

// EndpointDataSource 是路由模块内置的端点数据源。
// 它不支持并发注册或读写混用：所有端点必须在服务开始处理请求前由单线程完成注册。
// 配置完成后路由表不再修改，可并发执行只读查询。
type EndpointDataSource struct {
	_endpoints map[methods.HttpMethod]map[string]routing.IEndpoint
	_patterns  *RoutePatternCollection
	_started   atomic.Bool
}

func (t *EndpointDataSource) Ctor() {
	t._endpoints = make(map[methods.HttpMethod]map[string]routing.IEndpoint)
}

func (t *EndpointDataSource) CtorLifetime(lifetime hosting.IApplicationLifetime) {
	t.Ctor()
	if lifetime == nil {
		return
	}
	lifetime.ApplicationStarted().Register(func([]any) {
		t._started.Store(true)
	})
}

func (t *EndpointDataSource) CtorPattern(patterns *RoutePatternCollection) {
	t.Ctor()
	if patterns == nil {
		panic("EndpointDataSource: route pattern collection cannot be nil")
	}
	patterns.CtorSources(nil, t._endpoints)
	t._patterns = patterns
}

func (t *EndpointDataSource) CtorAll(lifetime hosting.IApplicationLifetime, patterns *RoutePatternCollection) {
	t.CtorLifetime(lifetime)
	patterns.CtorSources(lifetime, t._endpoints)
	t._patterns = patterns
}

// Endpoints 在 ApplicationStarted 之前返回内部路由表 map（含嵌套 map），供配置阶段写入；
// ApplicationStarted 之后返回两级快照。未通过 CtorLifetime 订阅到启动信号时，始终返回内部 map。
// 配置阶段只能在单线程下写入；配置完成后必须仅作只读访问。
func (t *EndpointDataSource) Endpoints() map[methods.HttpMethod]map[string]routing.IEndpoint {
	if t._started.Load() {
		snapshot := make(map[methods.HttpMethod]map[string]routing.IEndpoint, len(t._endpoints))
		for method, endpoints := range t._endpoints {
			copied := make(map[string]routing.IEndpoint, len(endpoints))
			for path, endpoint := range endpoints {
				copied[path] = endpoint
			}
			snapshot[method] = copied
		}
		return snapshot
	}
	return t._endpoints
}

// TryGetEndpoint 查找指定方法和已规范化路径对应的端点；本方法不执行路径规范化。
// 端点表完成配置且不再修改后，可被请求 goroutine 并发调用；不支持与注册或 map 修改并发执行。
func (t *EndpointDataSource) TryGetEndpoint(method methods.HttpMethod, path string) (routing.IEndpoint, map[string]string, bool) {
	if endpoint, found := t._patterns.ExactEndpoint(method, path); found {
		return endpoint, nil, found
	}
	endpoint, values, found := t._patterns.MatchPattern(method, path)
	return endpoint, values, found
}
