package routing

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func TestEndpointDataSourceNormalizesPathsAndSeparatesMethods(t *testing.T) {
	source := newTestEndpointDataSource()
	handler := completedHandler()
	source.AddRequestHandler("api", handler, methods.GET, newTestMetadata())
	source.AddRequestHandler("/posts/", handler, methods.POST, newTestMetadata())
	source.AddRequestHandler("", handler, methods.PUT, newTestMetadata())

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
	source.AddRequestHandler("api", countedHandler(&first), methods.GET, newTestMetadata())
	source.AddRequestHandler("/api/", countedHandler(&second), methods.GET, newTestMetadata())

	endpoint := source.Endpoints()[methods.GET]["/api"]
	if endpoint == nil {
		t.Fatal("route was not registered")
	}
	endpoint.RequestHandler()(newTestRoutingContext(methods.GET, "/api")).Wait()
	if first.Load() != 0 || second.Load() != 1 {
		t.Fatalf("handler calls = %d/%d, want 0/1", first.Load(), second.Load())
	}
}

func TestEndpointDataSourceReturnsSnapshots(t *testing.T) {
	source := newTestEndpointDataSource()
	source.AddRequestHandler("/api", completedHandler(), methods.GET, newTestMetadata())

	snapshot := source.Endpoints()
	delete(snapshot, methods.GET)
	original := source.Endpoints()
	if original[methods.GET]["/api"] == nil {
		t.Fatal("deleting the outer snapshot mutated the data source")
	}

	delete(snapshot, methods.GET)
	snapshot = source.Endpoints()
	delete(snapshot[methods.GET], "/api")
	original = source.Endpoints()
	if original[methods.GET]["/api"] == nil {
		t.Fatal("deleting the inner snapshot mutated the data source")
	}
}

func TestEndpointDataSourceConcurrentRegistrationAndReads(t *testing.T) {
	source := newTestEndpointDataSource()
	const workers = 16
	const iterations = 80

	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			for i := 0; i < iterations; i++ {
				path := fmt.Sprintf("/api/%d/%d", worker, i)
				source.AddRequestHandler(path, completedHandler(), methods.GET, newTestMetadata())
				for range source.Endpoints() {
				}
			}
		}(worker)
	}
	wait.Wait()

	if got := len(source.Endpoints()[methods.GET]); got != workers*iterations {
		t.Fatalf("endpoint count = %d, want %d", got, workers*iterations)
	}
}

func TestEndpointDataSourceRejectsInvalidInput(t *testing.T) {
	source := newTestEndpointDataSource()
	assertPanicContains(t, "request handler", func() {
		source.AddRequestHandler("/api", nil, methods.GET, newTestMetadata())
	})
	assertPanicContains(t, "metadata", func() {
		source.AddRequestHandler("/api", completedHandler(), methods.GET, nil)
	})
}

func TestEndpointFeatureConcurrentAccess(t *testing.T) {
	feature := core.New[*EndpointFeature]()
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
	source.AddRequestHandler("/api", countedHandler(&handlerCalls), methods.GET, newTestMetadata())
	expected := source.getEndpoint(methods.GET, "/api")
	middleware := &EndpointRoutingMiddleware{_source: source}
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
	source.AddRequestHandler("/api", completedHandler(), methods.GET, newTestMetadata())
	middleware := &EndpointRoutingMiddleware{_source: source}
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

func TestEndpointRoutingMiddlewarePrefersSingleEndpointLookup(t *testing.T) {
	expected := newTestEndpoint("lookup", completedHandler())
	source := &lookupEndpointDataSource{endpoint: expected}
	middleware := &EndpointRoutingMiddleware{_source: source}
	context := newTestRoutingContext(methods.GET, "/api")

	middleware.InvokeAsync(context, completedHandler()).Wait()

	if source.endpointsCalls.Load() != 0 {
		t.Fatalf("Endpoints() calls = %d, want 0 for a lookup-capable source", source.endpointsCalls.Load())
	}
	if context.GetEndPoint() != expected {
		t.Fatal("routing middleware did not use TryGetEndpoint")
	}
}

func TestEndpointRoutingMiddlewareDoesNotExecuteExistingEndpoint(t *testing.T) {
	source := newTestEndpointDataSource()
	var handlerCalls atomic.Int32
	source.AddRequestHandler("/api", countedHandler(&handlerCalls), methods.GET, newTestMetadata())
	existing := newTestEndpoint("existing", countedHandler(&handlerCalls))
	context := newTestRoutingContext(methods.GET, "/api")
	context.SetEndPoint(existing)
	middleware := &EndpointRoutingMiddleware{_source: source}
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
	middleware := &EndpointRoutingMiddleware{}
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, completedHandler())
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, completedHandler())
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, completedHandler())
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, completedHandler())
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

	task := (&EndpointMiddleware{}).InvokeAsync(context, completedHandler())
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
	task := (&EndpointMiddleware{}).InvokeAsync(context, func(abshttp.IHttpContext) threading.Task {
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
	middleware := &EndpointMiddleware{}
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

	existing := core.New[*EndpointFeature]()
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
	provider := services.BuildServiceProvider(nil)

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
	features features.IFeatureCollection
	endpoint absrouting.IEndpoint
}

type lookupEndpointDataSource struct {
	endpoint       absrouting.IEndpoint
	endpointsCalls atomic.Int32
}

func (t *lookupEndpointDataSource) Endpoints() map[methods.HttpMethod]map[string]absrouting.IEndpoint {
	t.endpointsCalls.Add(1)
	return nil
}

func (t *lookupEndpointDataSource) TryGetEndpoint(methods.HttpMethod, string) (absrouting.IEndpoint, bool) {
	return t.endpoint, t.endpoint != nil
}

var _ absrouting.IHttpContext = (*routingTestContext)(nil)

func (t *routingTestContext) Request() abshttp.IHttpRequest { return t.request }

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

func newTestEndpointDataSource() *EndpointDataSource {
	source := core.New[*EndpointDataSource]()
	return source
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
	AddRouting(services)
	provider := services.BuildServiceProvider(nil)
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
