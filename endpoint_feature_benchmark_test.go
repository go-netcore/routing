package routing

import (
	"testing"

	"github.com/go-netcore/core"
)

func TestEndpointFeatureReusesProperty(t *testing.T) {
	feature := core.New[*EndpointFeature]()
	first := feature.Endpoint()
	second := feature.Endpoint()
	if first != second {
		t.Fatal("Endpoint returned different property instances")
	}
}

func BenchmarkEndpointFeatureGet(b *testing.B) {
	feature := core.New[*EndpointFeature]()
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
	feature := core.New[*EndpointFeature]()
	endpoint := newTestEndpoint("benchmark", completedHandler())

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		feature.Endpoint().Set(endpoint)
	}
}

func BenchmarkEndpointFeatureGetParallel(b *testing.B) {
	feature := core.New[*EndpointFeature]()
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
