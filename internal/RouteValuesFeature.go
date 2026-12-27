// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"sync"

	"github.com/go-netcore/core"
)

// RouteValuesFeature is the default implementation of the request-scoped route
// values feature exposed by the package root.
type RouteValuesFeature struct {
	_once     sync.Once
	_values   map[string]string
	_property core.Property[map[string]string]
}

func (t *RouteValuesFeature) Ctor() {}

func (t *RouteValuesFeature) Ctor_(values map[string]string) {
	t._values = values
}

// RouteValues returns the request-scoped route values property.
func (t *RouteValuesFeature) RouteValues() core.Property[map[string]string] {
	t._once.Do(func() {
		t._property = core.PropertyFactory(func() map[string]string {
			return t._values
		}, func(values map[string]string) {
			t._values = values
		})
	})
	return t._property
}
