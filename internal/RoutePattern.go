// Copyright (c) 2025 18lii. All rights reserved. Use of this
// source code is governed by the Apache License 2.0, which can
// be found in the LICENSE file.

package internal

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-netcore/core/guid"
)

type routeSegmentKind uint8

const (
	routeSegmentLiteral routeSegmentKind = iota
	routeSegmentParameter
	routeSegmentCatchAll
)

type routeConstraintKind uint8

const (
	routeConstraintInt routeConstraintKind = iota
	routeConstraintGuid
	routeConstraintMinLength
	routeConstraintMaxLength
	routeConstraintRegex
)

type routeConstraint struct {
	_kind   routeConstraintKind
	_raw    string
	_length int
	_regex  *regexp.Regexp
}

type routeParameter struct {
	_name         string
	_constraint   *routeConstraint
	_optional     bool
	_hasDefault   bool
	_defaultValue string
}

type routeSegment struct {
	_kind           routeSegmentKind
	_literal        string
	_parameterIndex int
}

type routeValue struct {
	_name  string
	_value string
}

// RoutePattern is the internal compiled representation of a route template.
// RoutePattern values must be initialized with CtorRaw or ParseRoutePattern;
// the zero value is unsupported.
type RoutePattern struct {
	_rawText        string
	_normalizedText string
	_defaults       map[string]any
	_requiredValues map[string]any
	_segments       []routeSegment
	_parameters     []routeParameter
	_bucket         string
	_signature      string
	_precedence     []uint8
	_error          error
}

func (t *RoutePattern) Ctor() {
	t._defaults = make(map[string]any)
}

func (t *RoutePattern) CtorRaw(raw string) {
	t.Ctor()
	t._error = t.ParseRoutePattern(raw)
}

// RawText returns the original route pattern text supplied to ParseRoutePattern.
func (t *RoutePattern) RawText() string { return t._rawText }

// NormalizedText returns the normalized route pattern text used for registration.
func (t *RoutePattern) NormalizedText() string { return t._normalizedText }

// Defaults returns the default route values declared by the pattern.
func (t *RoutePattern) Defaults() map[string]any { return t._defaults }

// RequiredValues returns the required route values declared by the pattern.
func (t *RoutePattern) RequiredValues() map[string]any { return t._requiredValues }

// ParameterCount returns the number of parameters declared by the pattern.
func (t *RoutePattern) ParameterCount() int { return len(t._parameters) }

func (t *RoutePattern) Error() error { return t._error }

// TryMatch matches a request path against the pattern and writes matched route
// values into values when the match succeeds.
func (t *RoutePattern) TryMatch(path string, values map[string]string) bool {
	if t == nil {
		return false
	}
	var stack [16]string
	segments := splitRoutePath(NormalizeEndpointPath(path), stack[:0])
	return t.matchSegments(segments, values)
}

// SeparatorString returns the route segment separator. The minimal route
// pattern implementation always returns "/".
func (t *RoutePattern) SeparatorString() string { return "/" }

// matchSegments 按段匹配模板；失败时不修改调用方传入的后缀值映射。
func (t *RoutePattern) matchSegments(segments []string, values map[string]string) bool {
	if t == nil {
		return false
	}
	segmentCount := len(t._segments)
	if segmentCount == 0 {
		if len(segments) != 0 {
			return false
		}
		writeRouteValues(values, nil)
		return true
	}
	var stack [8]routeValue
	captured := stack[:0]
	last := t._segments[segmentCount-1]
	if last._kind == routeSegmentCatchAll {
		prefixCount := segmentCount - 1
		if len(segments) < prefixCount {
			return false
		}
		for index := 0; index < prefixCount; index++ {
			if !t.matchOneSegment(t._segments[index], segments[index], &captured) {
				return false
			}
		}
		catchAllValue := ""
		if len(segments) > prefixCount {
			catchAllValue = strings.Join(segments[prefixCount:], "/")
		}
		parameter := t._parameters[last._parameterIndex]
		captured = append(captured, routeValue{_name: parameter._name, _value: catchAllValue})
		writeRouteValues(values, captured)
		return true
	}

	minSegments := segmentCount
	optionalParameterIndex := -1
	if last._kind == routeSegmentParameter {
		parameter := t._parameters[last._parameterIndex]
		if parameter._optional || parameter._hasDefault {
			minSegments = segmentCount - 1
			optionalParameterIndex = last._parameterIndex
		}
	}
	if len(segments) < minSegments || len(segments) > segmentCount {
		return false
	}
	for index := 0; index < len(segments); index++ {
		if !t.matchOneSegment(t._segments[index], segments[index], &captured) {
			return false
		}
	}
	if len(segments) < segmentCount {
		if optionalParameterIndex < 0 {
			return false
		}
		parameter := t._parameters[optionalParameterIndex]
		if parameter._hasDefault {
			captured = append(captured, routeValue{_name: parameter._name, _value: parameter._defaultValue})
		}
	}
	writeRouteValues(values, captured)
	return true
}

// ParseRoutePattern 将路由模板解析为不可变匹配器，非法模板在配置期返回错误。
func (t *RoutePattern) ParseRoutePattern(raw string) error {
	rawText := raw
	if rawText == "" {
		rawText = "/"
	}
	normalized, err := t.normalizeRoutePatternText(rawText)
	if err != nil {
		return err
	}
	t._rawText = rawText
	t._normalizedText = normalized
	// pattern := &RoutePattern{
	// 	_rawText:        rawText,
	// 	_normalizedText: normalized,
	// }
	if normalized == "/" {
		return nil
	}

	segments := strings.Split(normalized[1:], "/")
	t._segments = make([]routeSegment, 0, len(segments))
	precedence := make([]uint8, 0, len(segments))
	signatures := make([]string, 0, len(segments))
	names := make(map[string]struct{}, len(segments))
	for index, segment := range segments {
		if segment == "" {
			return fmt.Errorf("route pattern %q contains an empty segment", rawText)
		}
		if strings.ContainsAny(segment, "{}") {
			if len(segment) < 3 || segment[0] != '{' || segment[len(segment)-1] != '}' {
				return fmt.Errorf("route pattern %q: segment %q must be a complete parameter segment", rawText, segment)
			}
			parameter, catchAll, err := t.parseRouteParameter(segment[1 : len(segment)-1])
			if err != nil {
				return fmt.Errorf("route pattern %q: segment %q: %w", rawText, segment, err)
			}
			if _, exists := names[parameter._name]; exists {
				return fmt.Errorf("route pattern %q contains duplicate parameter %q", rawText, parameter._name)
			}
			names[parameter._name] = struct{}{}
			if catchAll {
				if index != len(segments)-1 {
					return fmt.Errorf("route pattern %q: catch-all parameter %q must be the final segment", rawText, parameter._name)
				}
				t._segments = append(t._segments, routeSegment{
					_kind:           routeSegmentCatchAll,
					_parameterIndex: len(t._parameters),
				})
				t._parameters = append(t._parameters, parameter)
				precedence = append(precedence, 0)
				signatures = append(signatures, "C")
				continue
			}
			if (parameter._optional || parameter._hasDefault) && index != len(segments)-1 {
				return fmt.Errorf("route pattern %q: optional or default parameter %q must be the final segment", rawText, parameter._name)
			}
			if parameter._hasDefault {
				t._defaults[parameter._name] = parameter._defaultValue
			}
			t._segments = append(t._segments, routeSegment{
				_kind:           routeSegmentParameter,
				_parameterIndex: len(t._parameters),
			})
			t._parameters = append(t._parameters, parameter)
			precedence = append(precedence, t.routeParameterPrecedence(parameter))
			signatures = append(signatures, t.routeParameterSignature(parameter))
			continue
		}
		t._segments = append(t._segments, routeSegment{
			_kind:           routeSegmentLiteral,
			_literal:        segment,
			_parameterIndex: -1,
		})
		precedence = append(precedence, 5)
		signatures = append(signatures, "L:"+segment)
	}
	t._precedence = precedence
	t._signature = strings.Join(signatures, "/")
	if t._segments[0]._kind == routeSegmentLiteral {
		t._bucket = t._segments[0]._literal
	}
	return nil
}

func (t *RoutePattern) matchOneSegment(segment routeSegment, value string, captured *[]routeValue) bool {
	switch segment._kind {
	case routeSegmentLiteral:
		return value == segment._literal
	case routeSegmentParameter:
		if value == "" {
			return false
		}
		parameter := t._parameters[segment._parameterIndex]
		if parameter._constraint != nil && !matchRouteConstraint(parameter._constraint, value) {
			return false
		}
		*captured = append(*captured, routeValue{_name: parameter._name, _value: value})
		return true
	default:
		return false
	}
}

// normalizeRoutePatternText 统一前导斜杠和尾部斜杠，并拒绝空段、查询串与片段。
func (t *RoutePattern) normalizeRoutePatternText(raw string) (string, error) {
	if raw == "" {
		raw = "/"
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	if strings.Contains(raw, "//") {
		return "", fmt.Errorf("route pattern %q must not contain empty segments", raw)
	}
	for len(raw) > 1 && strings.HasSuffix(raw, "/") {
		raw = strings.TrimSuffix(raw, "/")
	}
	for _, segment := range strings.Split(strings.TrimPrefix(raw, "/"), "/") {
		if segment == "" || (strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}")) {
			continue
		}
		if strings.ContainsAny(segment, "?#") {
			return "", fmt.Errorf("route pattern %q must not contain a query string or fragment", raw)
		}
	}
	return raw, nil
}

// parseRouteParameter 解析参数名、可选/默认标记及约束；第二个返回值表示是否为通配符。
func (t *RoutePattern) parseRouteParameter(body string) (routeParameter, bool, error) {
	if body == "" {
		return routeParameter{}, false, errors.New("parameter name cannot be empty")
	}
	if body[0] == '*' {
		name := body[1:]
		if !t.isValidRouteParameterName(name) {
			return routeParameter{}, false, fmt.Errorf("invalid catch-all parameter name %q", name)
		}
		return routeParameter{_name: name, _optional: true}, true, nil
	}
	if !t.isRouteParameterNameStart(body[0]) {
		return routeParameter{}, false, fmt.Errorf("invalid parameter syntax %q", body)
	}
	index := 1
	for index < len(body) && t.isRouteParameterNamePart(body[index]) {
		index++
	}
	name := body[:index]
	rest := body[index:]
	parameter := routeParameter{_name: name}
	switch {
	case rest == "":
		return parameter, false, nil
	case rest == "?":
		parameter._optional = true
		return parameter, false, nil
	case strings.HasPrefix(rest, "="):
		defaultValue := rest[1:]
		if err := t.validateRouteDefaultValue(defaultValue); err != nil {
			return routeParameter{}, false, err
		}
		parameter._hasDefault = true
		parameter._defaultValue = defaultValue
		return parameter, false, nil
	case strings.HasPrefix(rest, ":"):
		constraint, optional, hasDefault, defaultValue, err := t.parseRouteConstraint(rest[1:])
		if err != nil {
			return routeParameter{}, false, err
		}
		parameter._constraint = constraint
		parameter._optional = optional
		parameter._hasDefault = hasDefault
		parameter._defaultValue = defaultValue
		if hasDefault && constraint != nil && !matchRouteConstraint(constraint, defaultValue) {
			return routeParameter{}, false, fmt.Errorf("default value %q of parameter %q does not satisfy constraint %s", defaultValue, name, constraint._raw)
		}
		return parameter, false, nil
	default:
		return routeParameter{}, false, fmt.Errorf("invalid parameter syntax %q", body)
	}
}

// parseRouteConstraint 解析约束名称、参数以及紧随其后的可选或默认标记。
func (t *RoutePattern) parseRouteConstraint(expression string) (*routeConstraint, bool, bool, string, error) {
	if expression == "" {
		return nil, false, false, "", errors.New("constraint name cannot be empty")
	}
	if !t.isRouteParameterNameStart(expression[0]) {
		return nil, false, false, "", fmt.Errorf("invalid constraint syntax %q", expression)
	}
	index := 1
	for index < len(expression) && t.isRouteParameterNamePart(expression[index]) {
		index++
	}
	name := expression[:index]
	rest := expression[index:]
	argument := ""
	hasArguments := false
	if strings.HasPrefix(rest, "(") {
		closeIndex, ok := t.findMatchingParenthesis(rest, 0)
		if !ok {
			return nil, false, false, "", fmt.Errorf("constraint %q has an unterminated argument", name)
		}
		argument = rest[1:closeIndex]
		rest = rest[closeIndex+1:]
		hasArguments = true
	}
	constraint, err := t.compileRouteConstraint(name, argument, hasArguments)
	if err != nil {
		return nil, false, false, "", err
	}
	switch {
	case rest == "":
		return constraint, false, false, "", nil
	case rest == "?":
		return constraint, true, false, "", nil
	case strings.HasPrefix(rest, "="):
		defaultValue := rest[1:]
		if err := t.validateRouteDefaultValue(defaultValue); err != nil {
			return nil, false, false, "", err
		}
		return constraint, false, true, defaultValue, nil
	default:
		return nil, false, false, "", fmt.Errorf("invalid constraint syntax %q", expression)
	}
}

// compareRoutePatternPrecedence 从左向右逐段比较预计算优先级，返回正数表示 left 优先。
func (t *RoutePattern) compareRoutePatternPrecedence(left, right *RoutePattern) int {
	if left == nil || right == nil {
		return 0
	}
	limit := len(left._precedence)
	if len(right._precedence) < limit {
		limit = len(right._precedence)
	}
	for index := 0; index < limit; index++ {
		if left._precedence[index] == right._precedence[index] {
			continue
		}
		if left._precedence[index] > right._precedence[index] {
			return 1
		}
		return -1
	}
	if len(left._precedence) == len(right._precedence) {
		return 0
	}
	if len(left._precedence) < len(right._precedence) {
		return 1
	}
	return -1
}

// compileRouteConstraint 在注册期编译内置约束，正则表达式只在此处编译一次。
func (t *RoutePattern) compileRouteConstraint(name, argument string, hasArguments bool) (*routeConstraint, error) {
	switch name {
	case "int":
		if hasArguments {
			return nil, errors.New("constraint \"int\" does not accept arguments")
		}
		return &routeConstraint{_kind: routeConstraintInt, _raw: "int"}, nil
	case "guid":
		if hasArguments {
			return nil, errors.New("constraint \"guid\" does not accept arguments")
		}
		return &routeConstraint{_kind: routeConstraintGuid, _raw: "guid"}, nil
	case "minlength", "maxlength":
		if !hasArguments {
			return nil, fmt.Errorf("constraint %q requires a length argument", name)
		}
		length, err := strconv.Atoi(strings.TrimSpace(argument))
		if err != nil || length < 0 {
			return nil, fmt.Errorf("constraint %q requires a non-negative integer argument", name)
		}
		kind := routeConstraintMinLength
		if name == "maxlength" {
			kind = routeConstraintMaxLength
		}
		return &routeConstraint{
			_kind:   kind,
			_raw:    fmt.Sprintf("%s(%d)", name, length),
			_length: length,
		}, nil
	case "regex":
		if !hasArguments || argument == "" {
			return nil, errors.New("constraint \"regex\" requires a non-empty expression")
		}
		compiled, err := regexp.Compile("^(?:" + argument + ")$")
		if err != nil {
			return nil, fmt.Errorf("invalid regex constraint %q: %w", argument, err)
		}
		return &routeConstraint{
			_kind:  routeConstraintRegex,
			_raw:   "regex(" + argument + ")",
			_regex: compiled,
		}, nil
	default:
		return nil, fmt.Errorf("unknown route constraint %q", name)
	}
}

func (t *RoutePattern) findMatchingParenthesis(value string, open int) (int, bool) {
	if open < 0 || open >= len(value) || value[open] != '(' {
		return 0, false
	}
	depth := 0
	escaped := false
	inClass := false
	for index := open; index < len(value); index++ {
		character := value[index]
		if escaped {
			escaped = false
			continue
		}
		if character == '\\' {
			escaped = true
			continue
		}
		if inClass {
			if character == ']' {
				inClass = false
			}
			continue
		}
		switch character {
		case '[':
			inClass = true
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

func (t *RoutePattern) validateRouteDefaultValue(value string) error {
	if value == "" {
		return errors.New("route default value cannot be empty")
	}
	if strings.ContainsAny(value, "{}") {
		return errors.New("route default value must not contain braces")
	}
	return nil
}

func (t *RoutePattern) isValidRouteParameterName(name string) bool {
	if name == "" || !t.isRouteParameterNameStart(name[0]) {
		return false
	}
	for index := 1; index < len(name); index++ {
		if !t.isRouteParameterNamePart(name[index]) {
			return false
		}
	}
	return true
}

func (t *RoutePattern) isRouteParameterNameStart(value byte) bool {
	return value == '_' || (value >= 'a' && value <= 'z') || (value >= 'A' && value <= 'Z')
}

func (t *RoutePattern) isRouteParameterNamePart(value byte) bool {
	return t.isRouteParameterNameStart(value) || (value >= '0' && value <= '9')
}

func (t *RoutePattern) routeParameterPrecedence(parameter routeParameter) uint8 {
	constrained := parameter._constraint != nil
	if parameter._optional || parameter._hasDefault {
		if constrained {
			return 2
		}
		return 1
	}
	if constrained {
		return 4
	}
	return 3
}

func (t *RoutePattern) routeParameterSignature(parameter routeParameter) string {
	constraint := ""
	if parameter._constraint != nil {
		constraint = parameter._constraint._raw
	}
	mode := "R"
	if parameter._optional {
		mode = "O"
	}
	if parameter._hasDefault {
		mode = "D"
	}
	return "P:" + constraint + ":" + mode
}

func matchRouteConstraint(constraint *routeConstraint, value string) bool {
	if constraint == nil {
		return true
	}
	switch constraint._kind {
	case routeConstraintInt:
		_, err := strconv.ParseInt(value, 10, 64)
		return err == nil
	case routeConstraintGuid:
		_, ok := guid.TryParse(value)
		return ok
	case routeConstraintMinLength:
		return utf8.RuneCountInString(value) >= constraint._length
	case routeConstraintMaxLength:
		return utf8.RuneCountInString(value) <= constraint._length
	case routeConstraintRegex:
		return constraint._regex != nil && constraint._regex.MatchString(value)
	default:
		return false
	}
}

// writeRouteValues 用本次成功匹配的参数覆盖目标映射，并清理旧键。
func writeRouteValues(values map[string]string, captured []routeValue) {
	if values == nil {
		return
	}
	for name := range values {
		delete(values, name)
	}
	for _, value := range captured {
		values[value._name] = value._value
	}
}

func splitRoutePath(path string, buffer []string) []string {
	if path == "" || path == "/" {
		return buffer[:0]
	}
	path = strings.TrimPrefix(path, "/")
	for {
		index := strings.IndexByte(path, '/')
		if index < 0 {
			return append(buffer, path)
		}
		buffer = append(buffer, path[:index])
		path = path[index+1:]
	}
}
