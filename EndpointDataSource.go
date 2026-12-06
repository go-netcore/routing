// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package routing

import (
	"strings"
	"sync"
)
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

type EndpointDataSource struct {
	_mu        sync.RWMutex
	_endpoints map[methods.HttpMethod]map[string]routing.IEndpoint
}

func (t *EndpointDataSource) Ctor() {
	t._mu.Lock()
	defer t._mu.Unlock()
	t._endpoints = make(map[methods.HttpMethod]map[string]routing.IEndpoint)
}

func (t *EndpointDataSource) Endpoints() map[methods.HttpMethod]map[string]routing.IEndpoint {
	t._mu.RLock()
	defer t._mu.RUnlock()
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

func (t *EndpointDataSource) AddRequestHandler(path string, handler http.RequestHandler, method methods.HttpMethod, metadata routing.IEndpointMetadata) {
	if handler == nil {
		panic("endpoint request handler cannot be nil")
	}
	if metadata == nil {
		panic("endpoint metadata cannot be nil")
	}
	path = normalizeEndpointPath(path)
	endpoint := core.New[*Endpoint](path, handler, metadata)

	t._mu.Lock()
	defer t._mu.Unlock()
	if t._endpoints == nil {
		t._endpoints = make(map[methods.HttpMethod]map[string]routing.IEndpoint)
	}
	if _, ok := t._endpoints[method]; !ok {
		t._endpoints[method] = make(map[string]routing.IEndpoint)
	}
	t._endpoints[method][path] = endpoint
}

func (t *EndpointDataSource) getEndpoint(method methods.HttpMethod, path string) routing.IEndpoint {
	endpoint, _ := t.TryGetEndpoint(method, path)
	return endpoint
}

// TryGetEndpoint 在锁内查找指定方法和路径对应的端点。
func (t *EndpointDataSource) TryGetEndpoint(method methods.HttpMethod, path string) (routing.IEndpoint, bool) {
	path = normalizeEndpointPath(path)
	t._mu.RLock()
	defer t._mu.RUnlock()
	if endpoints, ok := t._endpoints[method]; ok {
		endpoint, found := endpoints[path]
		return endpoint, found
	}
	return nil, false
}

func normalizeEndpointPath(path string) string {
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}
