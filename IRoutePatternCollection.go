// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package routing

import (
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
)

// IRoutePatternCollection registers route patterns for the built-in endpoint
// data source.
type IRoutePatternCollection interface {
	// Add compiles and registers a route pattern. Structural duplicates are
	// rejected, and calls made after ApplicationStarted return an error.
	Add(method methods.HttpMethod, path string, endpoint routing.IEndpoint) error
}
