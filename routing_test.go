// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-netcore/abs/hosting"
	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/features"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	nethttp "github.com/go-netcore/http"
	"github.com/go-netcore/routing/internal"
)

func AddRequestHandler(sources map[methods.HttpMethod]map[string]absrouting.IEndpoint, path string, handler abshttp.RequestHandler, method methods.HttpMethod, metadata absrouting.IEndpointMetadata) {
	if handler == nil {
		panic("endpoint request handler cannot be nil")
	}
	if metadata == nil {
		panic("endpoint metadata cannot be nil")
	}
	path = internal.NormalizeEndpointPath(path)
	endpoint := core.New[*Endpoint](path, handler, metadata)

	if sources == nil {
		sources = make(map[methods.HttpMethod]map[string]absrouting.IEndpoint)
	}
	if _, ok := sources[method]; !ok {
		sources[method] = make(map[string]absrouting.IEndpoint)
	}
	sources[method][path] = endpoint
}

func TestEndpointDataSourceNormalizesPathsAndSeparatesMethods(t *testing.T) {
	source := newTestEndpointDataSource()
	handler := completedHandler()
	AddRequestHandler(source.Endpoints(), "api", handler, methods.GET, newTestMetadata())
	AddRequestHandler(source.Endpoints(), "/posts/", handler, methods.POST, newTestMetadata())
	AddRequestHandler(source.Endpoints(), "", handler, methods.PUT, newTestMetadata())

	endpoints := source.Endpoints()
	if endpoints[methods.GET]["/api"] == nil {
		t.Fatal("GET /api was not normalized to /api")
	}
	if endpoints[methods.POST]["/posts"] == nil {
		t.Fatal("POST /posts/ was not normalized to /posts")
	}
	if endpoints[methods.PUT]["/"] == nil {
		t.Fatal("empty path was not normalized to /")
	}
	if endpoints[methods.POST]["/api"] != nil {
		t.Fatal("POST unexpectedly contains a GET route")
	}
}

func TestEndpointDataSourceLastRegistrationWins(t *testing.T) {
	source := newTestEndpointDataSource()
	var first, second atomic.Int32
	AddRequestHandler(source.Endpoints(), "api", countedHandler(&first), methods.GET, newTestMetadata())
	AddRequestHandler(source.Endpoints(), "/api/", countedHandler(&second), methods.GET, newTestMetadata())

	endpoint := source.Endpoints()[methods.GET]["/api"]
	if endpoint == nil {
		t.Fatal("route was not registered")
	}
	endpoint.RequestHandler()(newTestRoutingContext(methods.GET, "/api")).Wait()
	if first.Load() != 0 || second.Load() != 1 {
		t.Fatalf("handler calls = %d/%d, want 0/1", first.Load(), second.Load())
	}
}

func TestEndpointDataSourceReturnsInternalMapBeforeApplicationStarted(t *testing.T) {
	source := newTestEndpointDataSource()
	AddRequestHandler(source.Endpoints(), "/api", completedHandler(), methods.GET, newTestMetadata())

	endpoints := source.Endpoints()
	if endpoints[methods.GET]["/api"] == nil {
		t.Fatal("pre-start endpoint table is missing /api")
	}
	endpoints[methods.GET]["/late"] = newTestEndpoint("late", completedHandler())
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/late"); !ok {
		t.Fatal("pre-start Endpoints() did not return the internal endpoint maps")
	}
}

func TestEndpointDataSourceReturnsSnapshotsAfterApplicationStarted(t *testing.T) {
	lifetime := newTestApplicationLifetime()
	source := newTestEndpointDataSourceWithLifetime(lifetime)
	AddRequestHandler(source.Endpoints(), "/api", completedHandler(), methods.GET, newTestMetadata())
	lifetime.notifyStarted()

	snapshot := source.Endpoints()
	delete(snapshot, methods.GET)
	if endpoint, ok := source.Endpoints()[methods.GET]["/api"]; !ok || endpoint == nil {
		t.Fatal("deleting the outer snapshot mutated the data source")
	}

	snapshot = source.Endpoints()
	delete(snapshot[methods.GET], "/api")
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/api"); !ok {
		t.Fatal("deleting the inner snapshot mutated the data source")
	}
}

func TestEndpointDataSourceAllowsConcurrentReadsAfterApplicationStarted(t *testing.T) {
	lifetime := newTestApplicationLifetime()
	source := newTestEndpointDataSourceWithLifetime(lifetime)
	const workers = 16
	const iterations = 80
	for worker := 0; worker < workers; worker++ {
		AddRequestHandler(source.Endpoints(), fmt.Sprintf("/api/%d", worker), completedHandler(), methods.GET, newTestMetadata())
	}
	lifetime.notifyStarted()

	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			path := fmt.Sprintf("/api/%d", worker)
			for i := 0; i < iterations; i++ {
				if _, _, ok := source.TryGetEndpoint(methods.GET, path); !ok {
					t.Errorf("TryGetEndpoint(%q) did not find the registered endpoint", path)
					return
				}
				for method, endpoints := range source.Endpoints() {
					if method != methods.GET || len(endpoints) != workers {
						t.Errorf("snapshot = method %s, endpoint count %d; want %s and %d", method, len(endpoints), methods.GET, workers)
						return
					}
				}
			}
		}(worker)
	}
	wait.Wait()
}

func TestEndpointDataSourceRejectsInvalidInput(t *testing.T) {
	source := newTestEndpointDataSource()
	assertPanicContains(t, "request handler", func() {
		AddRequestHandler(source.Endpoints(), "/api", nil, methods.GET, newTestMetadata())
	})
	assertPanicContains(t, "metadata", func() {
		AddRequestHandler(source.Endpoints(), "/api", completedHandler(), methods.GET, nil)
	})
}

func TestEndpointFeatureConcurrentAccess(t *testing.T) {
	feature := core.New[*internal.EndpointFeature]()
	feature.Endpoint().Set(newTestEndpoint("initial", completedHandler()))

	const workers = 16
	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			for i := 0; i < 100; i++ {
				feature.Endpoint().Set(newTestEndpoint(fmt.Sprintf("%d-%d", worker, i), completedHandler()))
				if feature.Endpoint().Get() == nil {
					panic("endpoint unexpectedly became nil")
				}
			}
		}(worker)
	}
	wait.Wait()
}

func TestEndpointMetadataCollectionPreservesOrderAndReturnsSnapshots(t *testing.T) {
	metadata := newTestMetadata()
	metadata.Set("policy", "first")
	metadata.Set("policy", "second")

	got := metadata.Get("policy")
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Fatalf("metadata = %#v", got)
	}
	got[0] = "changed"
	fresh := metadata.Get("policy")
	if fresh[0] != "first" {
		t.Fatal("mutating the returned metadata slice changed internal state")
	}
}

func TestEndpointMetadataCollectionConcurrentAccess(t *testing.T) {
	metadata := newTestMetadata()
	const workers = 16
	const iterations = 80
	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			for i := 0; i < iterations; i++ {
				metadata.Set("values", worker*iterations+i)
				values := metadata.Get("values")
				if len(values) > 0 {
					values[0] = -1
				}
			}
		}(worker)
	}
	wait.Wait()
	if got := len(metadata.Get("values")); got != workers*iterations {
		t.Fatalf("metadata count = %d, want %d", got, workers*iterations)
	}
}

func TestEndpointRoutingMiddlewareMatchesAndContinues(t *testing.T) {
	source := newTestEndpointDataSource()
	var handlerCalls atomic.Int32
	AddRequestHandler(source.Endpoints(), "/api", countedHandler(&handlerCalls), methods.GET, newTestMetadata())
	expected, _, ok := source.TryGetEndpoint(methods.GET, "/api")
	if !ok {
		t.Fatal("endpoint not found")
	}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/api/")
	var nextCalls atomic.Int32

	next := func(ctx abshttp.IHttpContext) threading.Task {
		nextCalls.Add(1)
		if ctx.(absrouting.IHttpContext).GetEndPoint() != expected {
			t.Error("routing middleware did not publish the matched endpoint before next")
		}
		return threading.CompletedTask()
	}
	middleware.InvokeAsync(context, next).Wait()

	if nextCalls.Load() != 1 {
		t.Fatalf("next calls = %d, want 1", nextCalls.Load())
	}
	if handlerCalls.Load() != 0 {
		t.Fatalf("routing middleware executed the endpoint %d times", handlerCalls.Load())
	}
}

func TestEndpointRoutingMiddlewareNoMatchContinues(t *testing.T) {
	source := newTestEndpointDataSource()
	AddRequestHandler(source.Endpoints(), "/api", completedHandler(), methods.GET, newTestMetadata())
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.POST, "/api")
	nextCalled := false

	middleware.InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
		nextCalled = true
		return threading.CompletedTask()
	}).Wait()

	if !nextCalled || context.GetEndPoint() != nil {
		t.Fatalf("next called = %v, endpoint = %v", nextCalled, context.GetEndPoint())
	}
}

func TestEndpointRoutingMiddlewareUsesTryGetEndpoint(t *testing.T) {
	expected := newTestEndpoint("lookup", completedHandler())
	source := &tryGetEndpointDataSource{endpoint: expected}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/api")

	middleware.InvokeAsync(context, completedHandler()).Wait()

	if source.endpointsCalls.Load() != 0 {
		t.Fatalf("Endpoints() calls = %d, want 0", source.endpointsCalls.Load())
	}
	if context.GetEndPoint() != expected {
		t.Fatal("routing middleware did not use TryGetEndpoint")
	}
}

func TestEndpointRoutingMiddlewareDoesNotFallbackToEndpoints(t *testing.T) {
	source := &tryGetEndpointDataSource{}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/api")
	nextCalled := false

	middleware.InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
		nextCalled = true
		return threading.CompletedTask()
	}).Wait()

	if !nextCalled || context.GetEndPoint() != nil {
		t.Fatalf("next called = %v, endpoint = %v", nextCalled, context.GetEndPoint())
	}
	if source.endpointsCalls.Load() != 0 {
		t.Fatalf("Endpoints() calls = %d, want 0 when TryGetEndpoint misses", source.endpointsCalls.Load())
	}
}

func TestEndpointRoutingMiddlewareDoesNotExecuteExistingEndpoint(t *testing.T) {
	source := newTestEndpointDataSource()
	var handlerCalls atomic.Int32
	AddRequestHandler(source.Endpoints(), "/api", countedHandler(&handlerCalls), methods.GET, newTestMetadata())
	existing := newTestEndpoint("existing", countedHandler(&handlerCalls))
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(existing)
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	nextCalled := false

	middleware.InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
		nextCalled = true
		return threading.CompletedTask()
	}).Wait()

	if !nextCalled {
		t.Fatal("routing middleware did not continue the pipeline")
	}
	if handlerCalls.Load() != 0 {
		t.Fatalf("routing middleware executed an endpoint handler %d times", handlerCalls.Load())
	}
	if context.GetEndPoint() != existing {
		t.Fatal("routing middleware replaced an existing endpoint")
	}
}

func TestEndpointRoutingMiddlewareRejectsInvalidInputs(t *testing.T) {
	middleware := core.New[*internal.EndpointRoutingMiddleware]()
	assertPanicContains(t, "IHttpContext", func() {
		middleware.InvokeAsync(&plainHTTPContext{}, completedHandler())
	})
	assertPanicContains(t, "data source", func() {
		middleware.InvokeAsync(newTestRoutingContext(methods.GET, "/"), completedHandler())
	})
}

func TestEndpointMiddlewareExecutesOnceAndClearsEndpoint(t *testing.T) {
	var handlerCalls atomic.Int32
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(newTestEndpoint("api", countedHandler(&handlerCalls)))
	nextCalled := false

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
		nextCalled = true
		return threading.CompletedTask()
	})
	task.Wait()

	if task.IsCanceled() {
		t.Fatal("endpoint task was canceled")
	}
	if handlerCalls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", handlerCalls.Load())
	}
	if nextCalled {
		t.Fatal("endpoint middleware continued the pipeline after executing the endpoint")
	}
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after execution")
	}
}

func TestEndpointMiddlewareClearsEndpointAfterFailure(t *testing.T) {
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(newTestEndpoint("failure", func(abshttp.IHttpContext) threading.Task {
		task := threading.NewTask(func(...any) { panic("endpoint failure") })
		task.Catch(func(error) {})
		task.Start(nil)
		return task
	}))

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, completedHandler())
	task.Wait()
	if !task.IsCanceled() {
		t.Fatal("failed endpoint task was reported as successful")
	}
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after failure")
	}
}

func TestEndpointMiddlewarePreservesFailure(t *testing.T) {
	expected := errors.New("endpoint failed")
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(newTestEndpoint("failure", func(abshttp.IHttpContext) threading.Task {
		return threading.RunTaskWithError(func(...any) error {
			return expected
		}, nil)
	}))

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, completedHandler())
	task.Wait()

	if !task.IsCanceled() {
		t.Fatal("failed endpoint task was reported as successful")
	}
	failed, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("endpoint middleware task does not expose TaskWithError")
	}
	if err := failed.Error(); !errors.Is(err, expected) {
		t.Fatalf("endpoint error = %v, want %v", err, expected)
	}
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after failure")
	}
}

func TestEndpointMiddlewareConvertsHandlerPanicToTaskError(t *testing.T) {
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(newTestEndpoint("panic", func(abshttp.IHttpContext) threading.Task {
		panic("handler panic")
	}))

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, completedHandler())
	task.Wait()

	if !task.IsCanceled() {
		t.Fatal("panicking endpoint handler was reported as successful")
	}
	failed, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("endpoint middleware task does not expose TaskWithError")
	}
	if err := failed.Error(); err == nil || !strings.Contains(err.Error(), "handler panic") {
		t.Fatalf("panic error = %v, want handler panic", err)
	}
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after handler panic")
	}
}

func TestEndpointMiddlewareClearsEndpointAfterNilTask(t *testing.T) {
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(newTestEndpoint("nil-task", func(abshttp.IHttpContext) threading.Task { return nil }))

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, completedHandler())
	task.Wait()
	if !task.IsCanceled() {
		t.Fatal("nil endpoint task was reported as successful")
	}
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after a nil task")
	}
}

func TestEndpointMiddlewareClearsEndpointAfterHandlerCompletes(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	context := newTestRoutingContext(methods.GET, "/slow")
	context.SetEndPoint(newTestEndpoint("slow", func(abshttp.IHttpContext) threading.Task {
		return threading.RunTask(func(...any) {
			close(started)
			<-release
		}, nil)
	}))

	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, completedHandler())
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("endpoint handler did not start")
	}
	if context.GetEndPoint() == nil {
		t.Fatal("endpoint was cleared before the handler completed")
	}
	close(release)
	task.Wait()
	if context.GetEndPoint() != nil {
		t.Fatal("endpoint was not cleared after the handler completed")
	}
}

func TestEndpointMiddlewareNoEndpointContinues(t *testing.T) {
	context := newTestRoutingContext(methods.GET, "/missing")
	nextCalled := false
	task := (&internal.EndpointMiddleware{}).InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
		nextCalled = true
		return threading.CompletedTask()
	})
	task.Wait()
	if !nextCalled {
		t.Fatal("endpoint middleware did not continue when no endpoint was selected")
	}
}

func TestEndpointMiddlewareRejectsInvalidEndpoints(t *testing.T) {
	context := newTestRoutingContext(methods.GET, "/broken")
	context.SetEndPoint(&Endpoint{_displayName: "broken", _metadata: newTestMetadata()})
	middleware := &internal.EndpointMiddleware{}
	assertPanicContains(t, "request handler", func() {
		middleware.InvokeAsync(context, completedHandler())
	})
	assertPanicContains(t, "IHttpContext", func() {
		middleware.InvokeAsync(&plainHTTPContext{}, completedHandler())
	})
}

func TestDefaultEndpointHttpContextCreatesAndPreservesFeature(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultEndpointHttpContext](collection)
	if context.GetEndPoint() != nil {
		t.Fatal("new context unexpectedly contains an endpoint")
	}

	endpoint := newTestEndpoint("api", completedHandler())
	context.SetEndPoint(endpoint)
	if context.GetEndPoint() != endpoint {
		t.Fatal("SetEndPoint/GetEndPoint did not round-trip the endpoint")
	}
	context.SetEndPoint(nil)
	if context.GetEndPoint() != nil {
		t.Fatal("SetEndPoint(nil) did not clear the endpoint")
	}

	existing := core.New[*internal.EndpointFeature]()
	existing.Endpoint().Set(endpoint)
	collection.Set(core.TypeOf[absrouting.IEndpointFeature](), existing)
	preserved := core.New[*DefaultEndpointHttpContext](collection)
	if preserved.GetEndPoint() != endpoint {
		t.Fatal("existing endpoint feature was replaced")
	}
}

func TestDefaultEndpointHttpContextRejectsMissingFeature(t *testing.T) {
	collection := core.New[*features.FeatureCollection]()
	context := core.New[*DefaultEndpointHttpContext](collection)
	collection.Set(core.TypeOf[absrouting.IEndpointFeature](), nil)

	assertPanicContains(t, "endpoint feature", func() { context.GetEndPoint() })
	assertPanicContains(t, "feature collection", func() {
		(&DefaultEndpointHttpContext{}).Ctor_(nil)
	})
}

func TestEndpointRouteBuilderRegistersEndpoints(t *testing.T) {
	app, provider := newRoutingTestApp(t)
	builder := core.New[*EndpointRouteBuilder](app)
	var calls atomic.Int32
	builder.MapGet("health/", countedHandler(&calls))

	source := ginject.GetRequiredService[absrouting.IEndpointDataSource](provider)
	endpoint := source.Endpoints()[methods.GET]["/health"]
	if endpoint == nil {
		t.Fatal("MapGet did not register the normalized endpoint")
	}
	endpoint.RequestHandler()(newTestRoutingContext(methods.GET, "/health")).Wait()
	if calls.Load() != 1 {
		t.Fatalf("handler calls = %d, want 1", calls.Load())
	}
}

func TestAddRoutingRegistersDefaultServicesIdempotently(t *testing.T) {
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
	AddRouting(services)
	AddRouting(services)
	provider := services.BuildServiceProvider()

	first := ginject.GetRequiredService[absrouting.IEndpointDataSource](provider)
	second := ginject.GetRequiredService[absrouting.IEndpointDataSource](provider)
	if first != second {
		t.Fatal("AddRouting registered more than one endpoint data source")
	}

	factory := ginject.GetRequiredService[abshttp.IHttpContextFactory](provider)
	collection := core.New[*features.FeatureCollection]()
	context := factory.Create(collection)
	if _, ok := context.(absrouting.IHttpContext); !ok {
		t.Fatalf("context factory produced %T, want routing.IHttpContext", context)
	}
}

func TestRoutingExtensionsConfigureEndpointsAndPipeline(t *testing.T) {
	app, provider := newRoutingTestApp(t)
	UseDefaultRouting(app)
	if _, ok := app.GetProperty(endpointRouteBuilderProperty); !ok {
		t.Fatal("route builder property is missing")
	}

	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapGet("/health", completedHandler())
	}, true, app)
	source := ginject.GetRequiredService[absrouting.IEndpointDataSource](provider)
	if source.Endpoints()[methods.GET]["/health"] == nil {
		t.Fatal("UseDefaultEndpoints did not configure the route")
	}
}

func TestRoutingExtensionsRequireMatchingConfiguration(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	assertPanicContains(t, "UseDefaultRouting", func() {
		UseDefaultEndpoints(func(IEndpointRouteBuilder) {}, true, app)
	})
	assertPanicContains(t, "configure function", func() {
		UseDefaultEndpoints(nil, true, app)
	})
	assertPanicContains(t, "application builder", func() {
		UseDefaultRouting(nil)
	})

	app, _ = newRoutingTestApp(t)
	UseDefaultRouting(app)
	assertPanicContains(t, "inconsistent generic parameters", func() {
		UseEndpoints[*incompatibleEndpointBuilder](func(*incompatibleEndpointBuilder) {}, true, app)
	})
}

func TestRoutingPipelineExecutesEndpointEndToEnd(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	var calls atomic.Int32
	UseDefaultRouting(app)
	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapGet("/health", countedHandler(&calls))
	}, true, app)

	context := newTestRoutingContext(methods.GET, "/health")
	app.Build()(context).Wait()

	if calls.Load() != 1 {
		t.Fatalf("endpoint calls = %d, want 1", calls.Load())
	}
	if context.GetEndPoint() != nil {
		t.Fatal("pipeline did not clear the endpoint after execution")
	}
}

func TestRoutingPipelinePreservesFailure(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	expected := errors.New("pipeline endpoint failure")
	UseDefaultRouting(app)
	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapGet("/failure", func(abshttp.IHttpContext) threading.Task {
			return threading.RunTaskWithError(func(...any) error {
				return expected
			}, nil)
		})
	}, true, app)

	context := newTestRoutingContext(methods.GET, "/failure")
	task := app.Build()(context)
	task.Wait()

	if !task.IsCanceled() {
		t.Fatal("pipeline endpoint failure was reported as successful")
	}
	failed, ok := task.(threading.TaskWithError)
	if !ok {
		t.Fatal("pipeline task does not expose TaskWithError")
	}
	if err := failed.Error(); !errors.Is(err, expected) {
		t.Fatalf("pipeline error = %v, want %v", err, expected)
	}
	if context.GetEndPoint() != nil {
		t.Fatal("pipeline did not clear the endpoint after failure")
	}
}

func TestAddRoutingRejectsNilCollection(t *testing.T) {
	assertPanicContains(t, "service collection", func() { AddRouting(nil) })
}

type routingTestContext struct {
	abshttp.IHttpContext
	mu       sync.RWMutex
	request  abshttp.IHttpRequest
	response abshttp.IHttpResponse
	features features.IFeatureCollection
	endpoint absrouting.IEndpoint
}

type tryGetEndpointDataSource struct {
	endpoint       absrouting.IEndpoint
	endpointsCalls atomic.Int32
}

func (t *tryGetEndpointDataSource) Endpoints() map[methods.HttpMethod]map[string]absrouting.IEndpoint {
	t.endpointsCalls.Add(1)
	return nil
}

func (t *tryGetEndpointDataSource) TryGetEndpoint(methods.HttpMethod, string) (absrouting.IEndpoint, map[string]string, bool) {
	return t.endpoint, nil, t.endpoint != nil
}

var _ absrouting.IHttpContext = (*routingTestContext)(nil)

func (t *routingTestContext) Request() abshttp.IHttpRequest { return t.request }

func (t *routingTestContext) Response() abshttp.IHttpResponse { return t.response }

func (t *routingTestContext) Features() features.IFeatureCollection { return t.features }

func (t *routingTestContext) GetEndPoint() absrouting.IEndpoint {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.endpoint
}

func (t *routingTestContext) SetEndPoint(endpoint absrouting.IEndpoint) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.endpoint = endpoint
}

type routingTestRequest struct {
	abshttp.IHttpRequest
	method methods.HttpMethod
	path   string
}

func (t *routingTestRequest) Method() core.Property[methods.HttpMethod] {
	return core.PropertyFactory(func() methods.HttpMethod { return t.method }, func(value methods.HttpMethod) { t.method = value })
}

func (t *routingTestRequest) Path() core.Property[string] {
	return core.PropertyFactory(func() string { return t.path }, func(value string) { t.path = value })
}

type plainHTTPContext struct {
	abshttp.IHttpContext
}

type incompatibleEndpointBuilder struct {
	EndpointRouteBuilder
}

func newTestRoutingContext(method methods.HttpMethod, path string) *routingTestContext {
	collection := core.New[*features.FeatureCollection]()
	return &routingTestContext{
		request:  &routingTestRequest{method: method, path: path},
		features: collection,
	}
}

type testEndpointDataSource struct {
	*internal.EndpointDataSource
	patterns *internal.RoutePatternCollection
}

func newTestEndpointDataSource() *testEndpointDataSource {
	patterns := core.New[*internal.RoutePatternCollection]()
	source := core.New[*internal.EndpointDataSource]()
	source.CtorAll(nil, patterns)
	return &testEndpointDataSource{EndpointDataSource: source, patterns: patterns}
}

type testApplicationLifetime struct {
	started  *threading.CancellationTokenSource
	stopping *threading.CancellationTokenSource
	stopped  *threading.CancellationTokenSource
}

func newTestApplicationLifetime() *testApplicationLifetime {
	return &testApplicationLifetime{
		started:  threading.NewCancellationTokenSource(),
		stopping: threading.NewCancellationTokenSource(),
		stopped:  threading.NewCancellationTokenSource(),
	}
}

func (t *testApplicationLifetime) notifyStarted() {
	t.started.Cancel()
}

func (t *testApplicationLifetime) ApplicationStarted() *threading.CancellationToken {
	return t.started.Token()
}

func (t *testApplicationLifetime) ApplicationStopping() *threading.CancellationToken {
	return t.stopping.Token()
}

func (t *testApplicationLifetime) ApplicationStopped() *threading.CancellationToken {
	return t.stopped.Token()
}

func (t *testApplicationLifetime) StopApplication() {
	t.stopping.Cancel()
}

func newTestEndpointDataSourceWithLifetime(lifetime *testApplicationLifetime) *testEndpointDataSource {
	patterns := core.New[*internal.RoutePatternCollection]()
	source := core.New[*internal.EndpointDataSource]()
	source.CtorAll(lifetime, patterns)
	return &testEndpointDataSource{EndpointDataSource: source, patterns: patterns}
}

func newTestMetadata() absrouting.IEndpointMetadata {
	metadata := core.New[*internal.EndpointMetadataCollection]()
	return metadata
}

func newTestEndpoint(name string, handler abshttp.RequestHandler) absrouting.IEndpoint {
	return core.New[*Endpoint](name, handler, newTestMetadata())
}

func completedHandler() abshttp.RequestHandler {
	return func(abshttp.IHttpContext) threading.Task { return threading.CompletedTask() }
}

func countedHandler(calls *atomic.Int32) abshttp.RequestHandler {
	return func(abshttp.IHttpContext) threading.Task {
		calls.Add(1)
		return threading.CompletedTask()
	}
}

func newRoutingTestApp(t *testing.T) (*nethttp.ApplicationBuilder, core.IServiceProvider) {
	t.Helper()
	services := core.New[*ginject.ServiceCollection]()
	ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
	services.AddsSingletonByInstance(core.TypeOf[hosting.IApplicationLifetime](), newTestApplicationLifetime())
	AddRouting(services)
	provider := services.BuildServiceProvider()
	app := core.New[*nethttp.ApplicationBuilder](provider)
	return app, provider
}

func assertPanicContains(t *testing.T, want string, action func()) {
	t.Helper()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if !strings.Contains(fmt.Sprint(recovered), want) {
			t.Fatalf("panic = %q, want substring %q", recovered, want)
		}
	}()
	action()
}
