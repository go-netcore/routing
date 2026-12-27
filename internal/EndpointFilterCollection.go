// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/abs/routing"

// EndpointFilterCollection is a mutable filter collection shared between an
// endpoint filter builder and endpoint metadata. It is not concurrency-safe
// and must be modified only during configuration before requests start.
type EndpointFilterCollection struct {
	_filters []routing.IEndpointFilter
}

// Ctor initializes an empty endpoint filter collection.
func (t *EndpointFilterCollection) Ctor() {}

// Add appends filter to the collection.
func (t *EndpointFilterCollection) Add(filter routing.IEndpointFilter) {
	if filter == nil {
		panic("EndpointFilterCollection: filter cannot be nil")
	}
	t._filters = append(t._filters, filter)
}

// Filters returns the registered filters in registration order. The returned
// slice must be treated as read-only.
func (t *EndpointFilterCollection) Filters() []routing.IEndpointFilter {
	if t == nil {
		return nil
	}
	return t._filters
}
