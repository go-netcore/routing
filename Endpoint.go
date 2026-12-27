// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/routing/internal"
)

// Endpoint is default implementation of routing.IEndpoint
type Endpoint struct {
	_displayName    string
	_metadata       routing.IEndpointMetadata
	_requestHandler http.RequestHandler
}

func (t *Endpoint) Ctor() {
	metadata := &internal.EndpointMetadataCollection{}
	metadata.Ctor()
	t._metadata = metadata
}

func (t *Endpoint) Ctor_(name string, handler http.RequestHandler) {
	t.Ctor()
	t._displayName = name
	t._requestHandler = handler
}

func (t *Endpoint) Ctor__(name string, handler http.RequestHandler, metadata routing.IEndpointMetadata) {
	t._displayName = name
	t._requestHandler = handler
	t._metadata = metadata
}

// DisplayName represents the name of endpoint.
func (t *Endpoint) DisplayName() string { return t._displayName }

// Metadata of endpoint
func (t *Endpoint) Metadata() routing.IEndpointMetadata { return t._metadata }

// RequestHandler is handler of current endpoint.
func (t *Endpoint) RequestHandler() http.RequestHandler { return t._requestHandler }
