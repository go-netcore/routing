// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-netcore/abs/hosting"
	abshttp "github.com/go-netcore/abs/http"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/core"
	corelogging "github.com/go-netcore/core/logging"
	"github.com/go-netcore/core/threading"
	"github.com/go-netcore/ginject"
	nethttp "github.com/go-netcore/http"
	"github.com/go-netcore/logging"
	"github.com/go-netcore/routing/internal"
)

func newEndpointTestLogger(t *testing.T, buffer *bytes.Buffer) *logging.Logger[internal.EndpointMiddleware] {
	t.Helper()
	options := core.New[*corelogging.Options]()
	options.SetColor(false)
	options.SetLevel(corelogging.INFORMATION)
	options.SetWriter(buffer)
	logger := core.New[*logging.Logger[internal.EndpointMiddleware]]()
	logger.CtorOptions(*options)
	t.Cleanup(func() {
		if err := logger.CloseWithTimeout(time.Second); err != nil {
			t.Errorf("close endpoint test logger: %v", err)
		}
	})
	return logger
}

func flushEndpointTestLogger(t *testing.T, logger logging.ILogger[internal.EndpointMiddleware]) {
	t.Helper()
	lifecycle, ok := logger.(logging.IAsyncLogger[internal.EndpointMiddleware])
	if !ok {
		t.Fatal("endpoint test logger does not expose asynchronous lifecycle")
	}
	if err := lifecycle.Flush(time.Second); err != nil {
		t.Fatalf("flush endpoint test logger: %v", err)
	}
}

func TestEndpointMiddlewareEnableLogControlsSuccessMessage(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			middleware := &internal.EndpointMiddleware{}
			logger := newEndpointTestLogger(t, &output)
			middleware.Ctor_(logger, enabled)
			context := newTestRoutingContext("GET", "/health")
			context.SetEndPoint(newTestEndpoint("health", completedHandler()))

			middleware.InvokeAsync(context, completedHandler()).Wait()
			flushEndpointTestLogger(t, logger)

			hasMessage := strings.Contains(output.String(), "endpoint executed - health")
			if hasMessage != enabled {
				t.Fatalf("success log present = %v, want %v; output=%q", hasMessage, enabled, output.String())
			}
		})
	}
}

func TestEndpointMiddlewareFailureLogsRegardlessOfEnableLog(t *testing.T) {
	var output bytes.Buffer
	middleware := &internal.EndpointMiddleware{}
	logger := newEndpointTestLogger(t, &output)
	middleware.Ctor_(logger, false)
	context := newTestRoutingContext("GET", "/failure")
	context.SetEndPoint(newTestEndpoint("failure", func(abshttp.IHttpContext) threading.Task {
		return threading.RunTaskWithError(func(...any) error {
			return errors.New("expected failure")
		}, nil)
	}))

	middleware.InvokeAsync(context, completedHandler()).Wait()
	flushEndpointTestLogger(t, logger)

	if !strings.Contains(output.String(), "endpoint execute error - failure - expected failure") {
		t.Fatalf("failure log was suppressed when enablelog=false; output=%q", output.String())
	}
}

func TestRoutingExtensionsPropagateEnableLog(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			services := core.New[*ginject.ServiceCollection]()
			ginject.AddSingleton[abshttp.IMiddlewareFactory, *abshttp.MiddlewareFactory](services)
			services.AddsSingletonByInstance(core.TypeOf[hosting.IApplicationLifetime](), newTestApplicationLifetime())
			AddRouting(services)
			var output bytes.Buffer
			logger := newEndpointTestLogger(t, &output)
			services.ReplaceByFactory(core.TypeOf[*logging.Logger[internal.EndpointMiddleware]](), func(core.IServiceProvider) any {
				return logger
			}, ginject.Singleton)
			provider := services.BuildServiceProvider()
			app := core.New[*nethttp.ApplicationBuilder](provider)

			UseDefaultRouting(app)
			UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
				endpoints.MapGet("/health", completedHandler())
			}, enabled, app)
			context := newTestRoutingContext(methods.GET, "/health")
			app.Build()(context).Wait()
			flushEndpointTestLogger(t, logger)

			hasMessage := strings.Contains(output.String(), "endpoint executed - /health")
			if hasMessage != enabled {
				t.Fatalf("success log present = %v, want %v; output=%q", hasMessage, enabled, output.String())
			}
		})
	}
}
