// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"fmt"
	"sort"
	"sync/atomic"

	"github.com/go-netcore/abs/hosting"
	"github.com/go-netcore/abs/http/methods"
	"github.com/go-netcore/abs/routing"
	"github.com/go-netcore/core"
)

var errRouteRegistrationClosed = errors.New("route registration is not allowed after ApplicationStarted")

// RoutePatternCollection stores compiled route patterns used by the built-in
// endpoint data source. Registrations must complete before ApplicationStarted;
// after that the collection is read-only and supports concurrent lookups.
type RoutePatternCollection struct {
	_patterns     map[methods.HttpMethod]map[string][]*compiledRoutePattern
	_patternPaths map[methods.HttpMethod]map[string]struct{}
	_endpoints    map[methods.HttpMethod]map[string]routing.IEndpoint
	_started      atomic.Bool
}

func (t *RoutePatternCollection) Ctor() {
	t._patterns = make(map[methods.HttpMethod]map[string][]*compiledRoutePattern)
	t._patternPaths = make(map[methods.HttpMethod]map[string]struct{})
}

func (t *RoutePatternCollection) CtorLifetime(lifetime hosting.IApplicationLifetime) {
	t.Ctor()
	if lifetime == nil {
		return
	}
	lifetime.ApplicationStarted().Register(func([]any) {
		t._started.Store(true)
	})
}

func (t *RoutePatternCollection) CtorEndpoints(sources map[methods.HttpMethod]map[string]routing.IEndpoint) {
	t.Ctor()
	t._endpoints = sources
}

func (t *RoutePatternCollection) CtorSources(lifetime hosting.IApplicationLifetime, sources map[methods.HttpMethod]map[string]routing.IEndpoint) {
	t.CtorLifetime(lifetime)
	t._endpoints = sources
}

// IsStarted reports whether route registration has been closed by ApplicationStarted.
func (t *RoutePatternCollection) IsStarted() bool {
	return t != nil && t._started.Load()
}

// Add compiles and registers a route pattern for the built-in endpoint data
// source. Structural duplicates are rejected. Calls made after ApplicationStarted
// fail immediately without modifying the active route table.
func (t *RoutePatternCollection) Add(method methods.HttpMethod, path string, endpoint routing.IEndpoint) error {
	if t._started.Load() {
		return errRouteRegistrationClosed
	}
	if endpoint == nil {
		return fmt.Errorf("route pattern %q endpoint cannot be nil", path)
	}
	pattern := core.New[*RoutePattern](path)
	if pattern.Error() != nil {
		return pattern.Error()
	}
	if t._endpoints == nil {
		t._endpoints = make(map[methods.HttpMethod]map[string]routing.IEndpoint)
	}
	if t._patterns == nil {
		t._patterns = make(map[methods.HttpMethod]map[string][]*compiledRoutePattern)
	}
	if t._patternPaths == nil {
		t._patternPaths = make(map[methods.HttpMethod]map[string]struct{})
	}
	if endpoints := t._endpoints[method]; endpoints != nil {
		if _, exists := endpoints[pattern._normalizedText]; exists {
			return fmt.Errorf("duplicate route pattern %q", pattern._normalizedText)
		}
	}
	buckets := t._patterns[method]
	if buckets == nil {
		buckets = make(map[string][]*compiledRoutePattern)
		t._patterns[method] = buckets
	}
	bucket := pattern._bucket
	for _, entry := range buckets[bucket] {
		if entry != nil && entry._pattern != nil && entry._pattern._signature == pattern._signature {
			return fmt.Errorf("route pattern %q conflicts with existing pattern %q", pattern._normalizedText, entry._pattern._normalizedText)
		}
	}
	if t._endpoints[method] == nil {
		t._endpoints[method] = make(map[string]routing.IEndpoint)
	}
	if t._patternPaths[method] == nil {
		t._patternPaths[method] = make(map[string]struct{})
	}
	t._endpoints[method][pattern._normalizedText] = endpoint
	t._patternPaths[method][pattern._normalizedText] = struct{}{}
	entries := append(buckets[bucket], &compiledRoutePattern{_pattern: pattern, _endpoint: endpoint})
	sort.SliceStable(entries, func(left, right int) bool {
		return pattern.compareRoutePatternPrecedence(entries[left]._pattern, entries[right]._pattern) > 0
	})
	buckets[bucket] = entries
	return nil
}

// ExactEndpoint looks up an endpoint registered at the exact static path for
// method. Paths that belong to route patterns are excluded so they continue to
// pattern matching.
func (t *RoutePatternCollection) ExactEndpoint(method methods.HttpMethod, path string) (routing.IEndpoint, bool) {
	endpoints := t._endpoints[method]
	if len(endpoints) == 0 {
		return nil, false
	}
	if patternPaths := t._patternPaths[method]; patternPaths != nil {
		if _, isPattern := patternPaths[path]; isPattern {
			return nil, false
		}
	}
	endpoint, found := endpoints[path]
	return endpoint, found
}

// MatchPattern matches a normalized request path against registered route
// patterns for method and returns the selected endpoint and extracted route values.
func (t *RoutePatternCollection) MatchPattern(method methods.HttpMethod, path string) (routing.IEndpoint, map[string]string, bool) {
	buckets := t._patterns[method]
	if len(buckets) == 0 {
		return nil, nil, false
	}
	var stack [16]string
	segments := splitRoutePath(path, stack[:0])
	firstBucket := ""
	if len(segments) > 0 {
		firstBucket = segments[0]
	}
	var values map[string]string
	if entries := buckets[firstBucket]; len(entries) > 0 {
		if endpoint, matchedValues, found := t.matchPatternEntries(entries, segments, values); found {
			return endpoint, matchedValues, true
		} else {
			values = matchedValues
		}
	}
	if firstBucket != "" {
		if entries := buckets[""]; len(entries) > 0 {
			if endpoint, matchedValues, found := t.matchPatternEntries(entries, segments, values); found {
				return endpoint, matchedValues, true
			}
		}
	}
	return nil, nil, false
}

// matchPatternEntries 按预计算优先级逐个尝试桶内候选，只有完整匹配时才提交路由值。
func (t *RoutePatternCollection) matchPatternEntries(entries []*compiledRoutePattern, segments []string, values map[string]string) (routing.IEndpoint, map[string]string, bool) {
	for _, entry := range entries {
		if entry == nil || entry._pattern == nil || entry._endpoint == nil {
			continue
		}
		if values == nil {
			values = make(map[string]string, entry._pattern.ParameterCount())
		}
		if entry._pattern.matchSegments(segments, values) {
			return entry._endpoint, values, true
		}
	}
	return nil, values, false
}

type compiledRoutePattern struct {
	_pattern  *RoutePattern
	_endpoint routing.IEndpoint
}
