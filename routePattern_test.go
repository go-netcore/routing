// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	absrouting "github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/routing/internal"
)

func mustParseRoutePattern(t *testing.T, pattern string) *internal.RoutePattern {
	t.Helper()
	parsed, err := parseRoutePatternForTest(pattern)
	if err != nil {
		t.Fatalf("parseRoutePattern(%q): %v", pattern, err)
	}
	return parsed
}

func parseRoutePatternForTest(raw string) (*internal.RoutePattern, error) {
	pattern := core.New[*internal.RoutePattern](raw)
	return pattern, pattern.Error()
}

func TestParseRoutePatternAndMatch(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		path    string
		matched bool
		values  map[string]string
	}{
		{name: "root", pattern: "/", path: "/", matched: true, values: map[string]string{}},
		{name: "root mismatch", pattern: "/", path: "/api", matched: false},
		{name: "static", pattern: "/api/orders", path: "/api/orders/", matched: true, values: map[string]string{}},
		{name: "required parameter", pattern: "/api/orders/{id}", path: "/api/orders/42", matched: true, values: map[string]string{"id": "42"}},
		{name: "required parameter missing", pattern: "/api/orders/{id}", path: "/api/orders", matched: false},
		{name: "optional parameter absent", pattern: "/api/orders/{id?}", path: "/api/orders", matched: true, values: map[string]string{}},
		{name: "optional parameter present", pattern: "/api/orders/{id?}", path: "/api/orders/42", matched: true, values: map[string]string{"id": "42"}},
		{name: "default parameter absent", pattern: "/api/orders/{id=1}", path: "/api/orders", matched: true, values: map[string]string{"id": "1"}},
		{name: "default parameter present", pattern: "/api/orders/{id=1}", path: "/api/orders/9", matched: true, values: map[string]string{"id": "9"}},
		{name: "catch-all empty", pattern: "/api/files/{*path}", path: "/api/files", matched: true, values: map[string]string{"path": ""}},
		{name: "catch-all multiple", pattern: "/api/files/{*path}", path: "/api/files/a/b.txt", matched: true, values: map[string]string{"path": "a/b.txt"}},
		{name: "int valid", pattern: "/users/{id:int}", path: "/users/-42", matched: true, values: map[string]string{"id": "-42"}},
		{name: "int invalid", pattern: "/users/{id:int}", path: "/users/abc", matched: false},
		{name: "guid valid", pattern: "/users/{id:guid}", path: "/users/6f9619ff-8b86-d011-b42d-00cf4fc964ff", matched: true, values: map[string]string{"id": "6f9619ff-8b86-d011-b42d-00cf4fc964ff"}},
		{name: "guid invalid", pattern: "/users/{id:guid}", path: "/users/not-a-guid", matched: false},
		{name: "minlength unicode", pattern: "/users/{name:minlength(2)}", path: "/users/中文", matched: true, values: map[string]string{"name": "中文"}},
		{name: "minlength invalid", pattern: "/users/{name:minlength(2)}", path: "/users/a", matched: false},
		{name: "maxlength unicode", pattern: "/users/{name:maxlength(2)}", path: "/users/中文", matched: true, values: map[string]string{"name": "中文"}},
		{name: "maxlength invalid", pattern: "/users/{name:maxlength(2)}", path: "/users/abc", matched: false},
		{name: "regex valid", pattern: "/users/{name:regex(^[a-z]+$)}", path: "/users/abc", matched: true, values: map[string]string{"name": "abc"}},
		{name: "regex invalid", pattern: "/users/{name:regex(^[a-z]+$)}", path: "/users/abc1", matched: false},
		{name: "regex containing equals", pattern: "/users/{name:regex(a=b)}", path: "/users/a=b", matched: true, values: map[string]string{"name": "a=b"}},
		{name: "optional constraint absent", pattern: "/users/{id:int?}", path: "/users", matched: true, values: map[string]string{}},
		{name: "optional constraint present", pattern: "/users/{id:int?}", path: "/users/7", matched: true, values: map[string]string{"id": "7"}},
		{name: "optional constraint invalid", pattern: "/users/{id:int?}", path: "/users/x", matched: false},
		{name: "default constraint", pattern: "/users/{id:int=5}", path: "/users", matched: true, values: map[string]string{"id": "5"}},
		{name: "leading slash added", pattern: "api/orders/{id}", path: "api/orders/7", matched: true, values: map[string]string{"id": "7"}},
		{name: "case sensitive segment", pattern: "/Users/{id}", path: "/users/7", matched: false},
		{name: "case sensitive parameter", pattern: "/users/{id}", path: "/users/7", matched: true, values: map[string]string{"id": "7"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pattern := mustParseRoutePattern(t, test.pattern)
			values := map[string]string{"stale": "value"}
			matched := pattern.TryMatch(test.path, values)
			if matched != test.matched {
				t.Fatalf("TryMatch(%q) = %v, want %v", test.path, matched, test.matched)
			}
			if !matched {
				if values["stale"] != "value" {
					t.Fatalf("failed match mutated values: %#v", values)
				}
				return
			}
			if len(values) != len(test.values) {
				t.Fatalf("values = %#v, want %#v", values, test.values)
			}
			for name, want := range test.values {
				if got, ok := values[name]; !ok || got != want {
					t.Fatalf("value %q = %q/%v, want %q", name, got, ok, want)
				}
			}
		})
	}
}

func TestParseRoutePatternRejectsInvalidDefinitions(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{pattern: "/api//orders", want: "empty segments"},
		{pattern: "/api//", want: "empty segments"},
		{pattern: "//", want: "empty segments"},
		{pattern: "/api/orders?x=1", want: "query string or fragment"},
		{pattern: "/api/orders#fragment", want: "query string or fragment"},
		{pattern: "/api/orders/foo{id}", want: "complete parameter segment"},
		{pattern: "/api/{id}/{id}", want: "duplicate parameter"},
		{pattern: "/api/{id?}/detail", want: "final segment"},
		{pattern: "/api/{id=1}/detail", want: "final segment"},
		{pattern: "/api/{*path}/detail", want: "final segment"},
		{pattern: "/api/{id:unknown}", want: "unknown route constraint"},
		{pattern: "/api/{id:regex(a**)}", want: "invalid regex constraint"},
		{pattern: "/api/{id:minlength(-1)}", want: "non-negative integer"},
		{pattern: "/api/{id:minlength}", want: "requires a length argument"},
		{pattern: "/api/{id:int()}", want: "does not accept arguments"},
		{pattern: "/api/{id:int=abc}", want: "does not satisfy constraint"},
		{pattern: "/api/{id=}", want: "default value cannot be empty"},
		{pattern: "/api/{id=foo}bar}", want: "must not contain braces"},
		{pattern: "/api/{*}", want: "invalid catch-all parameter name"},
		{pattern: "/api/{*path:int}", want: "invalid catch-all parameter name"},
		{pattern: "/api/{*path?}", want: "invalid catch-all parameter name"},
		{pattern: "/api/{1id}", want: "invalid parameter syntax"},
		{pattern: "/api/{id:regex([a-z)}", want: "unterminated argument"},
	}
	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			_, err := parseRoutePatternForTest(test.pattern)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("parseRoutePattern(%q) error = %v, want substring %q", test.pattern, err, test.want)
			}
		})
	}
}

func TestParseRoutePatternTrimsSingleTrailingSlash(t *testing.T) {
	tests := []struct {
		pattern string
		want    string
	}{
		{pattern: "", want: "/"},
		{pattern: "/", want: "/"},
		{pattern: "/api/", want: "/api"},
		{pattern: "api/orders/", want: "/api/orders"},
	}
	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			pattern, err := parseRoutePatternForTest(test.pattern)
			if err != nil {
				t.Fatalf("parseRoutePattern(%q): %v", test.pattern, err)
			}
			if pattern.NormalizedText() != test.want {
				t.Fatalf("NormalizedText() = %q, want %q", pattern.NormalizedText(), test.want)
			}
		})
	}
}

func TestCompiledRoutePatternAccessors(t *testing.T) {
	pattern := mustParseRoutePattern(t, "api/orders/{id=1}")
	if pattern.RawText() != "api/orders/{id=1}" {
		t.Fatalf("RawText() = %q", pattern.RawText())
	}
	if pattern.SeparatorString() != "/" {
		t.Fatalf("SeparatorString() = %q", pattern.SeparatorString())
	}
	if pattern.Defaults()["id"] != "1" {
		t.Fatalf("Defaults() = %#v", pattern.Defaults())
	}
	if pattern.RequiredValues() != nil {
		t.Fatalf("RequiredValues() = %#v, want nil", pattern.RequiredValues())
	}
	root := mustParseRoutePattern(t, "")
	if root.RawText() != "/" || !root.TryMatch("/", nil) {
		t.Fatalf("empty pattern = %q, match=%v", root.RawText(), root.TryMatch("/", nil))
	}
}

func TestEndpointRouteBuilderRegistersPatternRoutes(t *testing.T) {
	app, _ := newRoutingTestApp(t)
	builder := core.New[*EndpointRouteBuilder](app)
	builder.MapGet("/users/{id:int}", completedHandler())
	builder.MapGet("/users/me", completedHandler())
	builder.MapGet("/users/{name:guid}", completedHandler())

	source := builder.DataSources()
	endpoint, _, ok := source.TryGetEndpoint(methods.GET, "/users/42")
	if !ok || endpoint.DisplayName() != "/users/{id:int}" {
		t.Fatalf("pattern lookup = %v, %v", endpoint, ok)
	}
	endpoint, _, ok = source.TryGetEndpoint(methods.GET, "/users/me")
	if !ok || endpoint.DisplayName() != "/users/me" {
		t.Fatalf("exact lookup = %v, %v", endpoint, ok)
	}
	endpoint, _, ok = source.TryGetEndpoint(methods.GET, "/users/6f9619ff-8b86-d011-b42d-00cf4fc964ff")
	if !ok || endpoint.DisplayName() != "/users/{name:guid}" {
		t.Fatalf("guid lookup = %v, %v", endpoint, ok)
	}

	assertPanicContains(t, "unknown route constraint", func() {
		builder.MapGet("/bad/{id:unknown}", completedHandler())
	})
	assertPanicContains(t, "duplicate route pattern", func() {
		builder.MapGet("/users/{id:int}", completedHandler())
	})
	assertPanicContains(t, "conflicts with existing pattern", func() {
		builder.MapGet("/users/{other:int}", completedHandler())
	})
}

func TestEndpointDataSourcePatternSnapshotAndLateRegistration(t *testing.T) {
	lifetime := newTestApplicationLifetime()
	source := newTestEndpointDataSourceWithLifetime(lifetime)
	expected := newTestEndpoint("users", completedHandler())
	if err := source.patterns.Add(methods.GET, "/users/{id:int}", expected); err != nil {
		t.Fatal(err)
	}
	lifetime.notifyStarted()

	snapshot := source.Endpoints()
	if snapshot[methods.GET]["/users/{id:int}"] != expected {
		t.Fatal("pattern route is missing from the snapshot")
	}
	delete(snapshot[methods.GET], "/users/{id:int}")
	if endpoint, _, ok := source.TryGetEndpoint(methods.GET, "/users/42"); !ok || endpoint != expected {
		t.Fatalf("snapshot mutation changed pattern lookup = %v, %v", endpoint, ok)
	}

	if err := source.patterns.Add(methods.GET, "/late/{id:int}", newTestEndpoint("late", completedHandler())); err == nil || !strings.Contains(err.Error(), "ApplicationStarted") {
		t.Fatalf("late pattern registration error = %v, want ApplicationStarted rejection", err)
	}
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/late/9"); ok {
		t.Fatal("late pattern registration modified the active route table")
	}
	if err := source.patterns.Add(methods.GET, "/late/{id:unknown}", newTestEndpoint("late", completedHandler())); err == nil || !strings.Contains(err.Error(), "ApplicationStarted") {
		t.Fatalf("late invalid pattern registration error = %v, want ApplicationStarted rejection", err)
	}
}

func TestEndpointRouteBuilderRejectsLateRegistration(t *testing.T) {
	lifetime := newTestApplicationLifetime()
	source := newTestEndpointDataSourceWithLifetime(lifetime)
	builder := &EndpointRouteBuilder{_sources: source, _pattern: source.patterns}
	lifetime.notifyStarted()

	assertPanicContains(t, "ApplicationStarted", func() {
		builder.MapGet("/late", completedHandler())
	})
	assertPanicContains(t, "ApplicationStarted", func() {
		builder.MapGet("/late/{id:int}", completedHandler())
	})
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/late"); ok {
		t.Fatal("late static route modified the active route table")
	}
	if _, _, ok := source.TryGetEndpoint(methods.GET, "/late/1"); ok {
		t.Fatal("late pattern route modified the active route table")
	}
}

func TestEndpointDataSourceAllowsConcurrentPatternReads(t *testing.T) {
	lifetime := newTestApplicationLifetime()
	source := newTestEndpointDataSourceWithLifetime(lifetime)
	expected := newTestEndpoint("users", completedHandler())
	if err := source.patterns.Add(methods.GET, "/users/{id:int}/{action?}", expected); err != nil {
		t.Fatal(err)
	}
	lifetime.notifyStarted()

	const workers = 16
	const iterations = 40
	var wait sync.WaitGroup
	wait.Add(workers)
	for worker := 0; worker < workers; worker++ {
		go func(worker int) {
			defer wait.Done()
			for index := 0; index < iterations; index++ {
				path := fmt.Sprintf("/users/%d/edit", worker*iterations+index)
				endpoint, _, ok := source.TryGetEndpoint(methods.GET, path)
				if !ok || endpoint != expected {
					t.Errorf("TryGetEndpoint(%q) = %v, %v", path, endpoint, ok)
					return
				}
				for range source.Endpoints() {
				}
			}
		}(worker)
	}
	wait.Wait()
}

func TestEndpointRoutingMiddlewarePublishesPatternRouteValues(t *testing.T) {
	source := newTestEndpointDataSource()
	expected := newTestEndpoint("user-action", completedHandler())
	if err := source.patterns.Add(methods.GET, "/users/{id:int}/{action?}", expected); err != nil {
		t.Fatal(err)
	}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/users/42/edit")
	nextCalled := false
	middleware.InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		nextCalled = true
		if context.GetEndPoint() != expected {
			t.Error("routing middleware did not publish the matched pattern endpoint")
		}
		if id, ok := Get(ctx, "id"); !ok || id != "42" {
			t.Errorf("route value id = %q/%v, want 42/true", id, ok)
		}
		if action, ok := Get(ctx, "action"); !ok || action != "edit" {
			t.Errorf("route value action = %q/%v, want edit/true", action, ok)
		}
		values := Values(ctx)
		if len(values) != 2 || values["id"] != "42" || values["action"] != "edit" {
			t.Errorf("route values = %#v", values)
		}
		values["id"] = "mutated"
		if id, _ := Get(ctx, "id"); id != "42" {
			t.Error("Values did not return a copy")
		}
		return threading.CompletedTask()
	}).Wait()
	if !nextCalled {
		t.Fatal("routing middleware did not continue the pipeline")
	}

	optionalContext := newTestRoutingContext(methods.GET, "/users/42")
	middleware.InvokeAsync(optionalContext, func(ctx abshttp.IHttpContext) threading.Task {
		if _, ok := Get(ctx, "action"); ok {
			t.Error("absent optional route value was published")
		}
		if values := Values(ctx); len(values) != 1 || values["id"] != "42" {
			t.Errorf("optional route values = %#v", values)
		}
		return threading.CompletedTask()
	}).Wait()
}

func TestEndpointRoutingMiddlewareDefaultAndExactRouteValues(t *testing.T) {
	source := newTestEndpointDataSource()
	expected := newTestEndpoint("orders", completedHandler())
	if err := source.patterns.Add(methods.GET, "/orders/{id:int=5}", expected); err != nil {
		t.Fatal(err)
	}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/orders")
	middleware.InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		if id, ok := Get(ctx, "id"); !ok || id != "5" {
			t.Errorf("default route value = %q/%v, want 5/true", id, ok)
		}
		return threading.CompletedTask()
	}).Wait()

	staticSource := newTestEndpointDataSource()
	AddRequestHandler(staticSource.Endpoints(), "/exact", completedHandler(), methods.GET, newTestMetadata())
	staticMiddleware := core.New[*internal.EndpointRoutingMiddleware](staticSource, applyRouteValues)
	staticContext := newTestRoutingContext(methods.GET, "/exact")
	staticMiddleware.InvokeAsync(staticContext, func(ctx abshttp.IHttpContext) threading.Task {
		if ctx.Features().Get(core.TypeOf[IRouteValuesFeature]()) != nil {
			t.Error("exact static route unexpectedly allocated a route values feature")
		}
		return threading.CompletedTask()
	}).Wait()
}

func TestEndpointRoutingMiddlewareClearsStaleRouteValues(t *testing.T) {
	source := newTestEndpointDataSource()
	patternEndpoint := newTestEndpoint("users", completedHandler())
	if err := source.patterns.Add(methods.GET, "/users/{id:int}", patternEndpoint); err != nil {
		t.Fatal(err)
	}
	AddRequestHandler(source.Endpoints(), "/exact", completedHandler(), methods.GET, newTestMetadata())
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	context := newTestRoutingContext(methods.GET, "/users/42")
	middleware.InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		if id, ok := Get(ctx, "id"); !ok || id != "42" {
			t.Errorf("initial route value = %q/%v, want 42/true", id, ok)
		}
		return threading.CompletedTask()
	}).Wait()

	context.SetEndPoint(nil)
	context.request.(*routingTestRequest).path = "/exact"
	middleware.InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		if values := Values(ctx); len(values) != 0 {
			t.Errorf("route values survived an exact route: %#v", values)
		}
		return threading.CompletedTask()
	}).Wait()

	context.SetEndPoint(nil)
	context.request.(*routingTestRequest).path = "/users/7"
	middleware.InvokeAsync(context, completedHandler()).Wait()
	context.SetEndPoint(nil)
	context.request.(*routingTestRequest).path = "/missing"
	middleware.InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		if values := Values(ctx); len(values) != 0 {
			t.Errorf("route values survived a routing miss: %#v", values)
		}
		return threading.CompletedTask()
	}).Wait()
}

func TestEndpointDataSourceMatchesTemplateTextAsRouteValue(t *testing.T) {
	source := newTestEndpointDataSource()
	expected := newTestEndpoint("braced", completedHandler())
	if err := source.patterns.Add(methods.GET, "/users/{value}", expected); err != nil {
		t.Fatal(err)
	}
	context := newTestRoutingContext(methods.GET, "/users/{value}")
	core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues).InvokeAsync(context, func(ctx abshttp.IHttpContext) threading.Task {
		if context.GetEndPoint() != expected {
			t.Error("braced segment did not select the pattern endpoint")
		}
		if value, ok := Get(ctx, "value"); !ok || value != "{value}" {
			t.Errorf("route value = %q/%v, want {value}/true", value, ok)
		}
		return threading.CompletedTask()
	}).Wait()

	constrainedSource := newTestEndpointDataSource()
	if err := constrainedSource.patterns.Add(methods.GET, "/users/{id:int}", expected); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := constrainedSource.TryGetEndpoint(methods.GET, "/users/{id}"); ok {
		t.Fatal("template text bypassed the int route constraint")
	}
}

func TestEndpointDataSourcePatternPrecedence(t *testing.T) {
	source := newTestEndpointDataSource()
	static := newTestEndpoint("static", completedHandler())
	committed := newTestEndpoint("constrained", completedHandler())
	parameter := newTestEndpoint("parameter", completedHandler())
	catchAll := newTestEndpoint("catch-all", completedHandler())
	endpoints := source.Endpoints()
	if endpoints[methods.GET] == nil {
		endpoints[methods.GET] = make(map[string]absrouting.IEndpoint)
	}
	endpoints[methods.GET]["/users/me"] = static
	if err := source.patterns.Add(methods.GET, "/users/{*path}", catchAll); err != nil {
		t.Fatal(err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{id}", parameter); err != nil {
		t.Fatal(err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{id:int}", committed); err != nil {
		t.Fatal(err)
	}
	middleware := core.New[*internal.EndpointRoutingMiddleware](source, applyRouteValues)
	match := func(path string) absrouting.IEndpoint {
		context := newTestRoutingContext(methods.GET, path)
		middleware.InvokeAsync(context, completedHandler()).Wait()
		return context.GetEndPoint()
	}
	if got := match("/users/42"); got != committed {
		t.Fatalf("constrained precedence = %v, want constrained endpoint", got)
	}
	if got := match("/users/abc"); got != parameter {
		t.Fatalf("parameter precedence = %v, want parameter endpoint", got)
	}
	if got := match("/users"); got != catchAll {
		t.Fatalf("catch-all precedence = %v, want catch-all endpoint", got)
	}
	if got := match("/users/me"); got != static {
		t.Fatalf("static precedence = %v, want exact endpoint", got)
	}

	bucketSource := newTestEndpointDataSource()
	emptyBucket := newTestEndpoint("empty-bucket", completedHandler())
	literalBucket := newTestEndpoint("literal-bucket", completedHandler())
	if err := bucketSource.patterns.Add(methods.GET, "/{section}/42", emptyBucket); err != nil {
		t.Fatal(err)
	}
	if err := bucketSource.patterns.Add(methods.GET, "/users/{id}", literalBucket); err != nil {
		t.Fatal(err)
	}
	bucketContext := newTestRoutingContext(methods.GET, "/users/42")
	core.New[*internal.EndpointRoutingMiddleware](bucketSource, applyRouteValues).InvokeAsync(bucketContext, completedHandler()).Wait()
	if bucketContext.GetEndPoint() != literalBucket {
		t.Fatal("first-literal bucket did not take precedence")
	}
}

func TestEndpointDataSourceRejectsStructuralPatternConflicts(t *testing.T) {
	source := newTestEndpointDataSource()
	if err := source.patterns.Add(methods.GET, "/users/{id}", newTestEndpoint("id", completedHandler())); err != nil {
		t.Fatal(err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{name}", newTestEndpoint("name", completedHandler())); err == nil || !strings.Contains(err.Error(), "conflicts with existing pattern") {
		t.Fatalf("structural conflict error = %v", err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{id}", newTestEndpoint("duplicate", completedHandler())); err == nil || !strings.Contains(err.Error(), "duplicate route pattern") {
		t.Fatalf("duplicate pattern error = %v", err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{id:int}", newTestEndpoint("int", completedHandler())); err != nil {
		t.Fatal(err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{name:int}", newTestEndpoint("int2", completedHandler())); err == nil || !strings.Contains(err.Error(), "conflicts with existing pattern") {
		t.Fatalf("constrained conflict error = %v", err)
	}
	if err := source.patterns.Add(methods.GET, "/users/{name:guid}", newTestEndpoint("guid", completedHandler())); err != nil {
		t.Fatalf("distinct constraint rejected: %v", err)
	}
}
