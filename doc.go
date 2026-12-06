// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by Apache-style license that can
// be found in the LICENSE file.

// Package routing implements the endpoint for HTTP routing.
//
// The package implements a extension for HTTP route, configuring
// endpoint routing in the form of middleware.
//
// # Dependency injection
//
// Use the static extension method AddRouting to register the
// necessary components of the routing service.
//
// # Middleware
//
// There are 4 methods go register middleware:
//
// 1. The static method UseDefaultRouting uses the built-in
// default IEndpointRouteBuilder implementation as endpoint
// builder and register middleware in the HTTP pipeline.
//
// 2. The static method UseRouting is a generic method using
// a custom implementation of IEndpointRouteBuilder as the
// endpoint builder and register middleware in the HTTP pipeline.
//
// 3. The static method UseDefaultEndpoints use the built-in
// default IEndpointRouteBuilder implementation as endpoint
// builder to build endpoints, for example:
//
//		UseDefaultEndpoints(func(endpoints IEndpointRouteBuilder) {
//		    // HTTP GET
//		    endpoints.MapGet("your_path", func(context http.IHttpContext) task.Task {
//		        // do something...
//		        query := context.Request().Query()
//		        if id, ok := query.Get()["id"]; ok {
//		            // do something...
//		            fmt.Println(id[0])
//		        }
//		        return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
//		    })
//
//		    // HTTP POST
//		    endpoints.MapPost("your_path", func(context http.IHttpContext) task.Task {
//		        // do something...
//		        body, err := context.Request().Body().Get().ReadToEnd()
//		        if err == nil {
//		            // do something...
//		            fmt.Println(body)
//		        }
//		        return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
//		    })
//
//		    // HTTP PUT
//		    endpoints.MapPut("your_path", func(context http.IHttpContext) task.Task {
//		        // do something...
//		        return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
//		    })
//
//		    // HTTP POST
//		    endpoints.MapDelete("your_path", func(context http.IHttpContext) task.Task {
//		        // do something...
//		        return context.Response().WriteAsync("your_content", "text/plain", "utf-8", nil)
//		    })
//		}, app)
//
//
// 4. The method UseEndpoints is the generic version of UseDefaultEndpoints
// using custom implementation of IEndpointRouteBuilder as endpoint
// builder to build endpoints, Same usage as UseDefaultEndpoints.
//
// # Core Object
//
// IEndpointRouteBuilder,
// EndpointRouteBuilder,
// EndpointDataSource,
package routing
// @ Create by 18lii 2023-1-12
