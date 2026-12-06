// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

package internal

import "github.com/go-netcore/core"

type RequestServicesFeature struct {
	_factory  core.IServiceScopeFactory
	_services core.IServiceProvider
	_scope    core.IServiceScope
	_reqServiceSet bool
}
func (t *RequestServicesFeature) Ctor() {}
func (t *RequestServicesFeature) Ctor_(factory core.IServiceScopeFactory) {
	if factory == nil {
		panic("")
	}
	t._factory = factory
}
func (t *RequestServicesFeature) RequestServices() core.Property[core.IServiceProvider] {
	return core.PropertyFactory(func() core.IServiceProvider {
		if !t._reqServiceSet {
			t._scope = t._factory.CreateScope()
			t._services = t._scope.ServiceProvider()
			t._reqServiceSet = true
		}
		return t._services
	}, func(s core.IServiceProvider) {
		t._services = s
		t._reqServiceSet = true
	})
}
