// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"testing"

	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/ginject"
	nethttp "github.com/go-netcore/http"
)

func TestEndpointConstructorsAndAccessors(t *testing.T) {
	var defaultEndpoint Endpoint
	defaultEndpoint.Ctor()
	if defaultEndpoint.Metadata() == nil {
		t.Fatal("Endpoint.Ctor() did not create default metadata")
	}

	handler := completedHandler()
	parameterized := &Endpoint{}
	parameterized.Ctor_("parameterized", handler)
	if parameterized.DisplayName() != "parameterized" || parameterized.RequestHandler() == nil || parameterized.Metadata() == nil {
		t.Fatal("Endpoint.Ctor_(name, handler) did not initialize the endpoint")
	}

	metadata := newTestMetadata()
	explicit := &Endpoint{}
	explicit.Ctor__("explicit", handler, metadata)
	if explicit.DisplayName() != "explicit" || explicit.RequestHandler() == nil || explicit.Metadata() != metadata {
		t.Fatal("Endpoint.Ctor__(name, handler, metadata) did not initialize the endpoint")
	}
}

func TestEndpointRouteBuilderMapsAllMethodsAndExposesState(t *testing.T) {
	app, provider := newRoutingTestApp(t)
	var nilBuilder EndpointRouteBuilder
	nilBuilder.Ctor()
	assertPanicContains(t, "constructor argument is nil", func() {
		nilBuilder.Ctor_(nil)
	})

	builder := core.New[*EndpointRouteBuilder](app)
	if builder.DataSources() == nil {
		t.Fatal("EndpointRouteBuilder.DataSources() returned nil")
	}
	if builder.ServiceProvider() != provider {
		t.Fatal("EndpointRouteBuilder.ServiceProvider() returned an unexpected provider")
	}
	if builder.CreateApplicationBuilder() == nil {
		t.Fatal("EndpointRouteBuilder.CreateApplicationBuilder() returned nil")
	}

	builder.MapPost("/post", completedHandler())
	builder.MapPut("/put", completedHandler())
	builder.MapDelete("/delete", completedHandler())
	for method, path := range map[methods.HttpMethod]string{
		methods.POST:   "/post",
		methods.PUT:    "/put",
		methods.DELETE: "/delete",
	} {
		if _, _, ok := builder.DataSources().TryGetEndpoint(method, path); !ok {
			t.Fatalf("Map%s did not register %s", method, path)
		}
	}

	assertPanicContains(t, "request handler", func() {
		builder.MapGet("/nil", nil)
	})
}

func TestDefaultEndpointHttpContextValueConstructor(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	base := nethttp.DefaultHttpContext{}
	base.Ctor_(collection)

	context := &DefaultEndpointHttpContext{}
	context.Ctor__(base)
	if context.Features() != collection {
		t.Fatal("DefaultEndpointHttpContext.Ctor__ did not preserve the feature collection")
	}

	endpoint := newTestEndpoint("value", completedHandler())
	context.SetEndPoint(endpoint)
	if context.GetEndPoint() != endpoint {
		t.Fatal("value-constructed endpoint context did not round-trip the endpoint")
	}
}

func TestDefaultEndpointHttpContextRejectsInvalidFeatureValues(t *testing.T) {
	invalid := &testFeatureCollection{endpointFeature: "invalid", revision: 1}
	invalidContext := &DefaultEndpointHttpContext{}
	assertPanicContains(t, "does not implement routing.IEndpointFeature", func() {
		invalidContext.Ctor_(invalid)
	})

	collection := &testFeatureCollection{}
	context := &DefaultEndpointHttpContext{}
	context.Ctor_(collection)
	collection.endpointFeature = "invalid"
	collection.revision++
	assertPanicContains(t, "does not implement routing.IEndpointFeature", func() {
		context.GetEndPoint()
	})
}

type testFeatureCollection struct {
	endpointFeature any
	revision        int
}

func (t *testFeatureCollection) Revision() int {
	return t.revision
}

func (t *testFeatureCollection) Get(typ core.Type) any {
	if typ != nil && typ.Guid() == core.TypeOf[absrouting.IEndpointFeature]().Guid() {
		return t.endpointFeature
	}
	return nil
}

func (t *testFeatureCollection) Set(typ core.Type, feature any) {
	if typ != nil && typ.Guid() == core.TypeOf[absrouting.IEndpointFeature]().Guid() {
		t.endpointFeature = feature
		t.revision++
	}
}

func (t *testFeatureCollection) Clone() features.IFeatureCollection {
	clone := *t
	return &clone
}

func TestRoutingExtensionsHandleExistingBuilderAndInvalidConfiguration(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	UseDefaultRouting(app)
	existing, ok := app.GetProperty(endpointRouteBuilderProperty)
	if !ok {
		t.Fatal("UseDefaultRouting did not install the route builder property")
	}
	UseRouting[*EndpointRouteBuilder](app)
	repeated, ok := app.GetProperty(endpointRouteBuilderProperty)
	if !ok || repeated != existing {
		t.Fatal("UseRouting replaced the existing compatible endpoint route builder")
	}
	assertPanicContains(t, "incompatible", func() {
		UseRouting[*incompatibleEndpointBuilder](app)
	})

	invalidApp, _ := newRoutingTestApp(t)
	invalidApp.SetProperty(endpointRouteBuilderProperty, "invalid")
	assertPanicContains(t, "unexpected type", func() {
		UseDefaultRouting(invalidApp)
	})

	appWithoutBuilder, _ := newRoutingTestApp(t)
	assertPanicContains(t, "call UseRouting first", func() {
		UseEndpoints[*EndpointRouteBuilder](func(*EndpointRouteBuilder) {}, true, appWithoutBuilder)
	})
	assertPanicContains(t, "configure function", func() {
		UseEndpoints[*EndpointRouteBuilder](nil, true, appWithoutBuilder)
	})

	configuredApp, configuredProvider := newRoutingTestApp(t)
	UseDefaultRouting(configuredApp)
	UseEndpoints[*EndpointRouteBuilder](func(builder *EndpointRouteBuilder) {
		builder.MapGet("/typed", completedHandler())
	}, true, configuredApp)
	source := ginject.GetRequiredService[absrouting.IEndpointDataSource](configuredProvider)
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/typed"); !ok {
		t.Fatal("UseEndpoints did not configure the typed endpoint route builder")
	}
}
