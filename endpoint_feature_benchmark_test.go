// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"testing"

	"github.com/go-netcore/core"
	"github.com/go-netcore/routing/internal"
)

func TestEndpointFeatureReusesProperty(t *testing.T) {
	feature := core.New[*internal.EndpointFeature]()
	first := feature.Endpoint()
	second := feature.Endpoint()
	if first != second {
		t.Fatal("Endpoint returned different property instances")
	}
}

func BenchmarkEndpointFeatureGet(b *testing.B) {
	feature := core.New[*internal.EndpointFeature]()
	endpoint := newTestEndpoint("benchmark", completedHandler())
	feature.Endpoint().Set(endpoint)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if feature.Endpoint().Get() != endpoint {
			b.Fatal("endpoint changed during benchmark")
		}
	}
}

func BenchmarkEndpointFeatureSet(b *testing.B) {
	feature := core.New[*internal.EndpointFeature]()
	endpoint := newTestEndpoint("benchmark", completedHandler())

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		feature.Endpoint().Set(endpoint)
	}
}

func BenchmarkEndpointFeatureGetParallel(b *testing.B) {
	feature := core.New[*internal.EndpointFeature]()
	endpoint := newTestEndpoint("benchmark", completedHandler())
	feature.Endpoint().Set(endpoint)

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if feature.Endpoint().Get() != endpoint {
				b.Fatal("endpoint changed during benchmark")
			}
		}
	})
}
