// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/routing/internal"
)

// IEndpointFilterBuilder appends endpoint filters to an endpoint registration.
type IEndpointFilterBuilder interface {
	// AddEndpointFilter registers a filter type and appends an instance
	// constructed by the application's service provider.
	AddEndpointFilter(routing.IEndpointFilter) IEndpointFilterBuilder
	// AddEndpointFilterByFactory creates and appends a filter using the
	// application's service provider.
	AddEndpointFilterByFactory(func(core.IServiceProvider) routing.IEndpointFilter) IEndpointFilterBuilder
	// Filters returns a snapshot of the filters in registration order.
	Filters() []routing.IEndpointFilter
}

type IEndpointFilterCollection interface {
	Filters() []routing.IEndpointFilter
}

// EndpointFilterBuilder is the default IEndpointFilterBuilder implementation.
type EndpointFilterBuilder struct {
	_services   core.IServiceProvider
	_collection *internal.EndpointFilterCollection
}

func (t *EndpointFilterBuilder) Ctor() {
	t._collection = core.New[*internal.EndpointFilterCollection]()
}

// CtorServices initializes the filter builder with the service provider used by
// factory-created filters.
func (t *EndpointFilterBuilder) CtorServices(services core.IServiceProvider) {
	t.Ctor()
	t._services = services
}

// Filters returns a snapshot of the filters in registration order.
func (t *EndpointFilterBuilder) Filters() []routing.IEndpointFilter {
	if t == nil || t._collection == nil {
		return nil
	}
	return append([]routing.IEndpointFilter(nil), t._collection.Filters()...)
}

// Collection returns the mutable collection shared with endpoint metadata.
// The collection must be modified only during configuration.
func (t *EndpointFilterBuilder) Collection() IEndpointFilterCollection {
	if t == nil {
		return nil
	}
	return t._collection
}

// AddEndpointFilter appends filter and returns the same builder for chaining.
func (t *EndpointFilterBuilder) AddEndpointFilter(filter routing.IEndpointFilter) IEndpointFilterBuilder {
	if filter == nil {
		panic("EndpointFilterBuilder: filter cannot be nil")
	}
	if t._services == nil {
		panic("EndpointFilterBuilder: the Service Provider is nil, check out the constructor")
	}
	if t._collection == nil {
		panic("EndpointFilterBuilder: filter collection is nil, check out the constructor")
	}
	constructed := t._services.CreateInstance(core.GetType(filter)).(routing.IEndpointFilter)
	t._collection.Add(constructed)
	return t
}

// AddEndpointFilterByFactory creates a filter with factory and appends it. The
// factory and its result must not be nil.
func (t *EndpointFilterBuilder) AddEndpointFilterByFactory(factory func(services core.IServiceProvider) routing.IEndpointFilter) IEndpointFilterBuilder {
	if factory == nil {
		panic("EndpointFilterBuilder: filter factory cannot be nil")
	}
	filter := factory(t._services)
	if filter == nil {
		panic("EndpointFilterBuilder: filter factory returned nil")
	}
	if t._collection == nil {
		panic("EndpointFilterBuilder: filter collection is nil, check out the constructor")
	}
	t._collection.Add(filter)
	return t
}
