// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import "fmt"
import (
	"github.com/go-netcore/abs/http"
	"github.com/go-netcore/core/threading"
)

type ExampleEndpointBuilder struct {
	EndpointRouteBuilder
}

var app http.IApplicationBuilder

func ExampleUseDefaultEndpoints() {
	UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
		// HTTP GET
		endpoints.MapGet("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			query := context.Request().Query()
			if id, ok := query.Get()["id"]; ok {
				// do something...
				fmt.Println(id[0])
			}
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP POST
		endpoints.MapPost("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			body, err := context.Request().Body().Get().ReadToEnd()
			if err == nil {
				// do something...
				fmt.Println(body)
			}
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP PUT
		endpoints.MapPut("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP DELETE
		endpoints.MapDelete("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})
	}, true, app)
}

func ExampleUseEndpoints() {
	UseEndpoints[*ExampleEndpointBuilder](func(endpoints *ExampleEndpointBuilder) {
		// HTTP GET
		endpoints.MapGet("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			query := context.Request().Query()
			if id, ok := query.Get()["id"]; ok {
				// do something...
				fmt.Println(id[0])
			}

			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP POST
		endpoints.MapPost("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			body, err := context.Request().Body().Get().ReadToEnd()
			if err == nil {
				// do something...
				fmt.Println(body)
			}
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP PUT
		endpoints.MapPut("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})

		// HTTP DELETE
		endpoints.MapDelete("your_path", func(context http.IHttpContext) threading.Task {
			// do something...
			return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
		})
	}, true, app)
}
