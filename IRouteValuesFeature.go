// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"strings"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core"
	"github.com/go-netcore/routing/internal"
)

// IRouteValuesFeature is the request-scoped feature that exposes parameter
// values extracted from the matched route pattern.
type IRouteValuesFeature interface {
	// RouteValues returns the route values associated with the current request.
	RouteValues() core.Property[map[string]string]
}

// Get returns the route value registered for name. An exact name match is
// preferred; when none exists, a unique case-insensitive match is returned.
func Get(ctx http.IHttpContext, name string) (string, bool) {
	if ctx == nil || name == "" {
		return "", false
	}
	values := valuesFromContext(ctx)
	if values == nil {
		return "", false
	}
	if value, ok := values[name]; ok {
		return value, true
	}
	var matched string
	found := false
	for key, value := range values {
		if !strings.EqualFold(key, name) {
			continue
		}
		if found {
			return "", false
		}
		matched = value
		found = true
	}
	return matched, found
}

// Values returns a copy of all route values associated with ctx, or nil when
// the request has no route values.
func Values(ctx http.IHttpContext) map[string]string {
	values := valuesFromContext(ctx)
	if len(values) == 0 {
		return nil
	}
	copied := make(map[string]string, len(values))
	for name, value := range values {
		copied[name] = value
	}
	return copied
}

// valuesFromContext 从请求级 Feature 中读取路由值；Feature 类型错误时 panic。
func valuesFromContext(ctx http.IHttpContext) map[string]string {
	if ctx == nil || ctx.Features() == nil {
		return nil
	}
	value := ctx.Features().Get(core.TypeOf[IRouteValuesFeature]())
	if value == nil {
		return nil
	}
	feature, ok := value.(IRouteValuesFeature)
	if !ok {
		panic("routing: stored feature does not implement IRouteValuesFeature")
	}
	property := feature.RouteValues()
	if property == nil {
		return nil
	}
	return property.Get()
}

// applyRouteValues 由内部路由中间件调用：values 为 nil 时清理旧 Feature，否则写入本次路由值。
func applyRouteValues(ctx http.IHttpContext, values map[string]string) {
	if ctx == nil {
		if values == nil {
			return
		}
		panic("EndpointRoutingMiddleware: http context cannot be nil")
	}
	features := ctx.Features()
	if features == nil {
		if values == nil {
			return
		}
		panic("EndpointRoutingMiddleware: context features cannot be nil")
	}
	routeValuesType := core.TypeOf[IRouteValuesFeature]()
	if values == nil {
		if features.Get(routeValuesType) != nil {
			features.Set(routeValuesType, nil)
		}
		return
	}
	feature := &internal.RouteValuesFeature{}
	feature.Ctor_(values)
	features.Set(routeValuesType, feature)
}
