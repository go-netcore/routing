// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import "strings"
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
)

type EndpointDataSource struct {
	_endpoints map[methods.HttpMethod]map[string]routing.IEndpoint
	_patterns  map[string]string
}

func (t *EndpointDataSource) Ctor() {
	t._endpoints = make(map[methods.HttpMethod]map[string]routing.IEndpoint)
}

func (t *EndpointDataSource) Endpoints() map[methods.HttpMethod]map[string]routing.IEndpoint {
	return t._endpoints
}

func (t *EndpointDataSource) AddRequestHandler(path string, handler http.RequestHandler, method methods.HttpMethod, metadata routing.IEndpointMetadata) {
	if handler == nil {
		return
	}
	if _, ok := t._endpoints[method]; !ok {
		t._endpoints[method] = make(map[string]routing.IEndpoint)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	t._endpoints[method][path] = core.New[*Endpoint](path, func(ctx http.IHttpContext) threading.Task {
		return handler(ctx)
	}, metadata)
}
