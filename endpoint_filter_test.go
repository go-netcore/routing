// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	"github.com/go-netcore/routing/internal"
)

type endpointFilterFunc func(context abshttp.IHttpContext) threading.TaskAny[any]

func (t endpointFilterFunc) OnRouting(context abshttp.IHttpContext) threading.TaskAny[any] {
	return t(context)
}

type comparableEndpointFilter struct {
	fn func(context abshttp.IHttpContext) threading.TaskAny[any]
}

func (t *comparableEndpointFilter) OnRouting(context abshttp.IHttpContext) threading.TaskAny[any] {
	return t.fn(context)
}

type endpointFilterDependency struct {
	Value string
}

type constructedEndpointFilter struct {
	Dependency *endpointFilterDependency
}

func (t *constructedEndpointFilter) Ctor() {}

func (t *constructedEndpointFilter) CtorDependency(dependency *endpointFilterDependency) {
	t.Dependency = dependency
}

func (t *constructedEndpointFilter) OnRouting(context abshttp.IHttpContext) threading.TaskAny[any] {
	return threading.FromResult[any](nil)
}

func endpointFilterFactory(filter endpointFilterFunc) func(core.IServiceProvider) absrouting.IEndpointFilter {
	return func(core.IServiceProvider) absrouting.IEndpointFilter {
		return filter
	}
}

func TestEndpointFilterBuilderValidationAndOrder(t *testing.T) {
	dependency := &endpointFilterDependency{Value: "injected"}
	services := core.New[*ginject.ServiceCollection]()
	services.AddsSingletonByInstance(core.TypeOf[*endpointFilterDependency](), dependency)
	provider := services.BuildServiceProvider()
	builder := core.New[*EndpointFilterBuilder](provider)
	firstPrototype := &constructedEndpointFilter{
		Dependency: &endpointFilterDependency{Value: "prototype"},
	}
	second := &comparableEndpointFilter{fn: func(abshttp.IHttpContext) threading.TaskAny[any] {
		return threading.FromResult[any](nil)
	}}

	if got := builder.AddEndpointFilter(firstPrototype); got.(*EndpointFilterBuilder) != builder {
		t.Fatal("AddEndpointFilter did not return the same builder")
	}
	assertPanicContains(t, "filter cannot be nil", func() {
		builder.AddEndpointFilter(nil)
	})
	assertPanicContains(t, "filter factory cannot be nil", func() {
		builder.AddEndpointFilterByFactory(nil)
	})
	assertPanicContains(t, "filter factory returned nil", func() {
		builder.AddEndpointFilterByFactory(func(core.IServiceProvider) absrouting.IEndpointFilter {
			return nil
		})
	})

	builder.AddEndpointFilterByFactory(func(services core.IServiceProvider) absrouting.IEndpointFilter {
		if services != provider {
			t.Fatal("factory did not receive the builder service provider")
		}
		return second
	})
	filters := builder.Filters()
	if len(filters) != 2 {
		t.Fatalf("filters = %#v, want two filters", filters)
	}
	first, ok := filters[0].(*constructedEndpointFilter)
	if !ok || first == nil {
		t.Fatalf("filters[0] = %T, want *constructedEndpointFilter", filters[0])
	}
	if first == firstPrototype {
		t.Fatal("AddEndpointFilter reused the prototype instance")
	}
	if first.Dependency != dependency {
		t.Fatalf("constructed filter dependency = %#v, want %#v", first.Dependency, dependency)
	}
	if filters[1] != second {
		t.Fatalf("filters[1] = %#v, want factory result %#v", filters[1], second)
	}
	filters[0] = nil
	if builder.Filters()[0] == nil {
		t.Fatal("Filters returned a slice that aliases the builder")
	}
}

func TestEndpointRouteBuilderBindsEndpointFilters(t *testing.T) {
	app, provider := newRoutingTestApp(t)
	builder := core.New[*EndpointRouteBuilder](app)
	firstPrototype := &constructedEndpointFilter{}
	secondPrototype := &constructedEndpointFilter{}

	getBuilder := builder.MapGet("filtered/", completedHandler())
	if getBuilder == nil {
		t.Fatal("MapGet returned a nil filter builder")
	}
	getBuilder.AddEndpointFilter(firstPrototype).AddEndpointFilter(secondPrototype)
	postBuilder := builder.MapPost("/filtered", completedHandler())
	if postBuilder == nil {
		t.Fatal("MapPost returned a nil filter builder")
	}
	if getBuilder == postBuilder {
		t.Fatal("different endpoints unexpectedly share a filter builder")
	}

	source := ginject.GetRequiredService[absrouting.IEndpointDataSource](provider)
	getEndpoint := source.Endpoints()[methods.GET]["/filtered"]
	if getEndpoint == nil {
		t.Fatal("GET /filtered was not registered")
	}
	values := getEndpoint.Metadata().Get("__endpoint_filters")
	if len(values) != 1 {
		t.Fatalf("filter metadata = %#v, want one collection", values)
	}
	collection, ok := values[0].(*internal.EndpointFilterCollection)
	if !ok || collection == nil {
		t.Fatalf("filter metadata[0] = %T, want *internal.EndpointFilterCollection", values[0])
	}
	filters := collection.Filters()
	if len(filters) != 2 {
		t.Fatalf("filters = %#v, want two filters", filters)
	}
	first, ok := filters[0].(*constructedEndpointFilter)
	if !ok || first == nil {
		t.Fatalf("filters[0] = %T, want *constructedEndpointFilter", filters[0])
	}
	second, ok := filters[1].(*constructedEndpointFilter)
	if !ok || second == nil {
		t.Fatalf("filters[1] = %T, want *constructedEndpointFilter", filters[1])
	}
	if first == firstPrototype || second == secondPrototype {
		t.Fatal("endpoint metadata reused a registered prototype instance")
	}
	if first == second {
		t.Fatal("endpoint filters unexpectedly share the same constructed instance")
	}

	postEndpoint := source.Endpoints()[methods.POST]["/filtered"]
	if postEndpoint == nil {
		t.Fatal("POST /filtered was not registered")
	}
	postValues := postEndpoint.Metadata().Get("__endpoint_filters")
	if len(postValues) != 1 {
		t.Fatalf("POST filter metadata = %#v, want one collection", postValues)
	}
	postCollection, ok := postValues[0].(*internal.EndpointFilterCollection)
	if !ok || postCollection == nil {
		t.Fatalf("POST filter metadata[0] = %T, want *internal.EndpointFilterCollection", postValues[0])
	}
	if filters := postCollection.Filters(); len(filters) != 0 {
		t.Fatalf("POST /filtered inherited GET filters: %#v", filters)
	}
}

func TestEndpointFilterPipelineRunsInOrderAndShortCircuits(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	blocked := errors.New("blocked by endpoint filter")
	var mu sync.Mutex
	var order []string
	record := func(name string) {
		mu.Lock()
		order = append(order, name)
		mu.Unlock()
	}
	var handlerCalls atomic.Int32

	UseDefaultRouting(app)
	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapGet("/blocked", func(abshttp.IHttpContext) threading.Task {
			handlerCalls.Add(1)
			return threading.CompletedTask()
		}).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
			record("first")
			return threading.FromResult[any](nil)
		}))).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
			record("second")
			return threading.FromResult[any](blocked)
		}))).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
			record("third")
			return threading.FromResult[any](nil)
		})))
	}, false, app)

	context := newTestRoutingContext(methods.GET, "/blocked")
	task := app.Build()(context)
	task.Wait()

	if !task.IsCanceled() {
		t.Fatal("filter rejection was reported as a successful task")
	}
	if err := threading.TaskErrorOf(task); !errors.Is(err, blocked) {
		t.Fatalf("pipeline error = %v, want %v", err, blocked)
	}
	if handlerCalls.Load() != 0 {
		t.Fatalf("handler calls = %d, want 0", handlerCalls.Load())
	}
	mu.Lock()
	gotOrder := append([]string(nil), order...)
	mu.Unlock()
	if len(gotOrder) != 2 || gotOrder[0] != "first" || gotOrder[1] != "second" {
		t.Fatalf("filter order = %#v, want [first second]", gotOrder)
	}
	if context.GetEndPoint() != nil {
		t.Fatal("pipeline did not clear the endpoint after filter short-circuit")
	}
}

func TestEndpointFilterAsyncChainContinuesToHandler(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var secondCalls atomic.Int32
	var handlerCalls atomic.Int32

	UseDefaultRouting(app)
	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		endpoints.MapGet("/async", func(abshttp.IHttpContext) threading.Task {
			handlerCalls.Add(1)
			return threading.CompletedTask()
		}).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
			return threading.RunTaskAny(func(...any) any {
				close(started)
				<-release
				return nil
			}, nil)
		}))).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
			secondCalls.Add(1)
			return threading.FromResult[any](nil)
		})))
	}, false, app)

	context := newTestRoutingContext(methods.GET, "/async")
	task := app.Build()(context)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("asynchronous endpoint filter did not start")
	}
	if secondCalls.Load() != 0 {
		t.Fatal("second filter ran before the first filter completed")
	}
	close(release)
	task.Wait()

	if task.IsCanceled() {
		t.Fatalf("async filter chain failed: %v", threading.TaskErrorOf(task))
	}
	if secondCalls.Load() != 1 || handlerCalls.Load() != 1 {
		t.Fatalf("second filter/handler calls = %d/%d, want 1/1", secondCalls.Load(), handlerCalls.Load())
	}
	if context.GetEndPoint() != nil {
		t.Fatal("pipeline did not clear the endpoint after async filters")
	}
}

func TestEndpointFilterFailuresAreIsolated(t *testing.T) {
	tests := []struct {
		name   string
		filter endpointFilterFunc
		want   string
	}{
		{
			name: "panic",
			filter: func(abshttp.IHttpContext) threading.TaskAny[any] {
				panic("filter exploded")
			},
			want: "filter exploded",
		},
		{
			name: "nil task",
			filter: func(abshttp.IHttpContext) threading.TaskAny[any] {
				return nil
			},
			want: "nil task",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app, _ := newRoutingTestApp(t)
			var handlerCalls atomic.Int32
			UseDefaultRouting(app)
			UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
				endpoints.MapGet("/failure", func(abshttp.IHttpContext) threading.Task {
					handlerCalls.Add(1)
					return threading.CompletedTask()
				}).AddEndpointFilterByFactory(endpointFilterFactory(test.filter))
			}, false, app)

			context := newTestRoutingContext(methods.GET, "/failure")
			task := app.Build()(context)
			task.Wait()
			if !task.IsCanceled() {
				t.Fatal("filter failure was reported as successful")
			}
			if err := threading.TaskErrorOf(task); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("filter error = %v, want substring %q", err, test.want)
			}
			if handlerCalls.Load() != 0 {
				t.Fatalf("handler calls = %d, want 0", handlerCalls.Load())
			}
			if context.GetEndPoint() != nil {
				t.Fatal("pipeline did not clear the endpoint after filter failure")
			}
		})
	}
}

type filterTestResponse struct {
	abshttp.IHttpResponse
	status        int
	started       bool
	completeCalls int
}

func (t *filterTestResponse) StatusCode() core.Property[int] {
	return core.PropertyFactory(func() int { return t.status }, func(value int) { t.status = value })
}

func (t *filterTestResponse) HasStarted() bool { return t.started }

func (t *filterTestResponse) CompleteAsync() threading.Task {
	t.completeCalls++
	t.started = true
	return threading.CompletedTask()
}

func TestEndpointFilterShortCircuitCompletesResponse(t *testing.T) {
	tests := []struct {
		name       string
		initial    int
		wantStatus int
	}{
		{name: "default status becomes 500", initial: 200, wantStatus: 500},
		{name: "explicit status is preserved", initial: 403, wantStatus: 403},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app, _ := newRoutingTestApp(t)
			blocked := errors.New("filter response")
			UseDefaultRouting(app)
			UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
				endpoints.MapGet("/short", completedHandler()).AddEndpointFilterByFactory(endpointFilterFactory(endpointFilterFunc(func(abshttp.IHttpContext) threading.TaskAny[any] {
					return threading.FromResult[any](blocked)
				})))
			}, false, app)

			response := &filterTestResponse{status: test.initial}
			context := newTestRoutingContext(methods.GET, "/short")
			context.response = response
			task := app.Build()(context)
			task.Wait()

			if err := threading.TaskErrorOf(task); !errors.Is(err, blocked) {
				t.Fatalf("pipeline error = %v, want %v", err, blocked)
			}
			if response.status != test.wantStatus {
				t.Fatalf("response status = %d, want %d", response.status, test.wantStatus)
			}
			if response.completeCalls != 1 || !response.started {
				t.Fatalf("response completion = calls=%d started=%v, want 1/true", response.completeCalls, response.started)
			}
			if context.GetEndPoint() != nil {
				t.Fatal("pipeline did not clear the endpoint after filter short-circuit")
			}
		})
	}
}
