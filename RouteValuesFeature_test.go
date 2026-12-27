// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"testing"

	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/core"
	"github.com/go-netcore/routing/internal"
)

type routeValuesTestContext struct {
	http.IHttpContext
	features features.IFeatureCollection
}

func (t *routeValuesTestContext) Features() features.IFeatureCollection { return t.features }

type wrongRouteValuesFeatureCollection struct{}

func (*wrongRouteValuesFeatureCollection) Revision() int      { return 0 }
func (*wrongRouteValuesFeatureCollection) Get(core.Type) any  { return "invalid" }
func (*wrongRouteValuesFeatureCollection) Set(core.Type, any) {}
func (*wrongRouteValuesFeatureCollection) Clone() features.IFeatureCollection {
	return &wrongRouteValuesFeatureCollection{}
}

func TestRouteValuesFeatureGetAndValuesSnapshot(t *testing.T) {
	feature := &internal.RouteValuesFeature{}
	feature.Ctor_(map[string]string{"id": "42", "action": "edit"})
	if values := feature.RouteValues().Get(); values["id"] != "42" || values["action"] != "edit" {
		t.Fatalf("feature route values = %#v", values)
	}

	collection := core.New[*features.FeatureCollection]()
	collection.Set(core.TypeOf[IRouteValuesFeature](), feature)
	ctx := &routeValuesTestContext{features: collection}

	if value, ok := Get(ctx, "id"); !ok || value != "42" {
		t.Fatalf("Get(id) = %q/%v, want 42/true", value, ok)
	}
	if _, ok := Get(ctx, "missing"); ok {
		t.Fatal("Get(missing) unexpectedly found a value")
	}
	if _, ok := Get(ctx, ""); ok {
		t.Fatal("Get(empty) unexpectedly found a value")
	}
	if _, ok := Get(nil, "id"); ok {
		t.Fatal("Get(nil context) unexpectedly found a value")
	}

	values := Values(ctx)
	if len(values) != 2 || values["id"] != "42" {
		t.Fatalf("Values() = %#v", values)
	}
	values["id"] = "mutated"
	if value, _ := Get(ctx, "id"); value != "42" {
		t.Fatal("Values() did not return a copy")
	}
}

func TestRouteValuesFeatureZeroValueAndInvalidFeature(t *testing.T) {
	feature := &internal.RouteValuesFeature{}
	if feature.RouteValues() == nil {
		t.Fatal("zero-value RouteValuesFeature returned a nil property")
	}
	if feature.RouteValues().Get() != nil {
		t.Fatal("zero-value RouteValuesFeature returned non-nil values")
	}

	ctx := &routeValuesTestContext{features: &wrongRouteValuesFeatureCollection{}}
	defer func() {
		if recovered := recover(); recovered == nil {
			t.Fatal("invalid route values feature did not panic")
		}
	}()
	Get(ctx, "id")
}

func TestRouteValuesFeatureCaseInsensitiveFallback(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	feature := &internal.RouteValuesFeature{}
	feature.Ctor_(map[string]string{"id": "42"})
	collection.Set(core.TypeOf[IRouteValuesFeature](), feature)
	ctx := &routeValuesTestContext{features: collection}

	if value, ok := Get(ctx, "ID"); !ok || value != "42" {
		t.Fatalf("Get(ID) = %q/%v, want 42/true", value, ok)
	}
	if _, ok := Get(ctx, "missing"); ok {
		t.Fatal("Get(missing) unexpectedly found a value")
	}

	ambiguous := &internal.RouteValuesFeature{}
	ambiguous.Ctor_(map[string]string{"id": "1", "ID": "2"})
	collection.Set(core.TypeOf[IRouteValuesFeature](), ambiguous)
	if _, ok := Get(ctx, "Id"); ok {
		t.Fatal("ambiguous case-insensitive lookup unexpectedly matched")
	}
	if value, ok := Get(ctx, "id"); !ok || value != "1" {
		t.Fatalf("exact Get(id) = %q/%v, want 1/true", value, ok)
	}
}
