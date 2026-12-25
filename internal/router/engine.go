// Package router implements the Centrifugo → NATS routing engine.
//
// Core concepts:
//
//   - Route: a single rule with name, source filter, match, target, priority,
//     and continue_on_match flag.
//   - Matcher: evaluates a match pattern against a Centrifugo channel.
//     Three built-in types: exact, prefix, template (regex deferred to Phase 6).
//   - Engine: sorted list of enabled routes; thread-safe for reads and writes,
//     supports runtime CRUD via the Admin API.
//
// Variable substitution uses two placeholders:
//
//   - {channel} — the raw Centrifugo channel
//   - {user} / {client} / {source} — request metadata
//   - {name} — any placeholder declared in a template pattern, extracted at match time
package router

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"centrifugo-proxy/internal/model"
)

// MatchType identifies the match strategy for a route.
type MatchType string

const (
	MatchTypeExact    MatchType = "exact"
	MatchTypePrefix   MatchType = "prefix"
	MatchTypeTemplate MatchType = "template"
	// MatchTypeRegex is reserved for Phase 6 — kept here for config validation.
	MatchTypeRegex MatchType = "regex"
)

// Match describes how a route decides whether to fire for a given channel.
type Match struct {
	Type    MatchType `yaml:"type" json:"type" mapstructure:"type"`
	Pattern string    `yaml:"pattern" json:"pattern" mapstructure:"pattern"`
}

// Target describes what subject a matched route produces.
type Target struct {
	Subject string `yaml:"subject" json:"subject" mapstructure:"subject"`
}

// Route is one entry in the routing table.
type Route struct {
	Name            string `yaml:"name" json:"name" mapstructure:"name"`
	Enabled         bool   `yaml:"enabled" json:"enabled" mapstructure:"enabled"`
	Source          string `yaml:"source" json:"source" mapstructure:"source"`
	Priority        int    `yaml:"priority" json:"priority" mapstructure:"priority"`
	Match           Match  `yaml:"match" json:"match" mapstructure:"match"`
	Target          Target `yaml:"target" json:"target" mapstructure:"target"`
	ContinueOnMatch bool   `yaml:"continue_on_match" json:"continue_on_match" mapstructure:"continue_on_match"`
}

// MatchResult is returned by Engine.Match — it records a fired rule and the
// variables extracted from the channel for subject template substitution.
type MatchResult struct {
	RouteName string
	Subject   string
	Extracted map[string]string
}

// Engine evaluates routes against proxy requests and produces NATS subjects.
// Thread-safe: Subjects() holds RLock; SetRoutes/AddRoute/UpdateRoute/DeleteRoute hold Lock.
type Engine struct {
	mu        sync.RWMutex
	routes    []Route
	maxFanout int
	dedupe    bool
}

// Config controls Engine behaviour.
type Config struct {
	MaxFanout int  `yaml:"max_fanout" json:"max_fanout" mapstructure:"max_fanout"`
	Dedupe    bool `yaml:"dedupe" json:"dedupe" mapstructure:"dedupe"`
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{MaxFanout: 10, Dedupe: true}
}

// NewEngine builds a routing engine from a list of routes.
// Only enabled routes are kept; routes are sorted by priority desc.
func NewEngine(routes []Route, cfg Config) (*Engine, error) {
	e := &Engine{maxFanout: cfg.MaxFanout, dedupe: cfg.Dedupe}
	if e.maxFanout <= 0 {
		e.maxFanout = 10
	}
	if err := e.SetRoutes(routes); err != nil {
		return nil, err
	}
	return e, nil
}

// Routes returns the sorted enabled routes (copy). Useful for Admin status.
func (e *Engine) Routes() []Route {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := make([]Route, len(e.routes))
	copy(out, e.routes)
	return out
}

// SetRoutes replaces the entire route table. Enabled routes are sorted by priority desc.
// Returns an error if any route is invalid; the table is left unchanged.
func (e *Engine) SetRoutes(routes []Route) error {
	filtered := make([]Route, 0, len(routes))
	for _, r := range routes {
		if !r.Enabled {
			continue
		}
		if err := validateRoute(r); err != nil {
			return err
		}
		filtered = append(filtered, r)
	}

	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].Priority > filtered[j].Priority
	})

	e.mu.Lock()
	e.routes = filtered
	e.mu.Unlock()
	return nil
}

// AddRoute validates and inserts a new route (if name not taken).
func (e *Engine) AddRoute(route Route) error {
	if err := validateRoute(route); err != nil {
		return err
	}
	if !route.Enabled {
		return fmt.Errorf("route must be enabled to be added")
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	for _, r := range e.routes {
		if r.Name == route.Name {
			return fmt.Errorf("route %q already exists", route.Name)
		}
	}
	e.routes = append(e.routes, route)
	sort.SliceStable(e.routes, func(i, j int) bool {
		return e.routes[i].Priority > e.routes[j].Priority
	})
	return nil
}

// UpdateRoute replaces an existing route by name. Returns ErrRouteNotFound if absent.
func (e *Engine) UpdateRoute(route Route) error {
	if err := validateRoute(route); err != nil {
		return err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	for i, r := range e.routes {
		if r.Name == route.Name {
			if !route.Enabled {
				e.routes = append(e.routes[:i], e.routes[i+1:]...)
			} else {
				e.routes[i] = route
				sort.SliceStable(e.routes, func(ii, jj int) bool {
					return e.routes[ii].Priority > e.routes[jj].Priority
				})
			}
			return nil
		}
	}
	return ErrRouteNotFound{Name: route.Name}
}

// DeleteRoute removes a route by name. Returns ErrRouteNotFound if absent.
func (e *Engine) DeleteRoute(name string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, r := range e.routes {
		if r.Name == name {
			e.routes = append(e.routes[:i], e.routes[i+1:]...)
			return nil
		}
	}
	return ErrRouteNotFound{Name: name}
}

// ErrRouteNotFound is returned when an Admin operation targets a missing route.
type ErrRouteNotFound struct{ Name string }

func (e ErrRouteNotFound) Error() string { return fmt.Sprintf("route %q not found", e.Name) }

// Subjects evaluates all enabled routes for the given request and returns
// the deduplicated list of NATS subjects to publish to.
// Returns an empty slice (not an error) when no routes match.
func (e *Engine) Subjects(req *model.ProxyRequest) ([]string, []MatchResult) {
	if e == nil {
		return nil, nil
	}

	e.mu.RLock()
	defer e.mu.RUnlock()

	results := make([]MatchResult, 0, e.maxFanout)
	seen := make(map[string]struct{}, e.maxFanout)
	subjects := make([]string, 0, e.maxFanout)

	for _, r := range e.routes {
		if r.Source != "" && r.Source != string(req.Type) {
			continue
		}

		extracted, ok := matchRoute(r.Match, req.Channel)
		if !ok {
			continue
		}

		subject := renderSubject(r.Target.Subject, extracted, req)

		if !isValidSubject(subject) {
			continue
		}

		if e.dedupe {
			if _, dup := seen[subject]; dup {
				continue
			}
			seen[subject] = struct{}{}
		}

		results = append(results, MatchResult{
			RouteName: r.Name,
			Subject:   subject,
			Extracted: extracted,
		})
		subjects = append(subjects, subject)

		if len(subjects) >= e.maxFanout {
			break
		}

		if !r.ContinueOnMatch {
			break
		}
	}

	return subjects, results
}

// ---- matchers ----

func matchRoute(m Match, channel string) (map[string]string, bool) {
	switch m.Type {
	case MatchTypeExact:
		if m.Pattern == channel {
			return map[string]string{}, true
		}
		return nil, false

	case MatchTypePrefix:
		if strings.HasPrefix(channel, m.Pattern) {
			return map[string]string{}, true
		}
		return nil, false

	case MatchTypeTemplate:
		return matchTemplate(m.Pattern, channel)

	case MatchTypeRegex:
		return matchRegex(m.Pattern, channel)

	default:
		return nil, false
	}
}

// matchRegex matches channel against a compiled Go regex.
// Named capture groups become extracted variables, e.g. "(?P<device_id>\d+)" → extracted["device_id"]="394".
// Pattern is pre-compiled by validateRoute — any invalid regex is rejected at config load time.
func matchRegex(pattern, channel string) (map[string]string, bool) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		// Should not happen — validateRoute pre-compiles.
		return nil, false
	}
	m := re.FindStringSubmatchIndex(channel)
	if m == nil {
		return nil, false
	}

	out := make(map[string]string, len(re.SubexpNames()))
	for i, name := range re.SubexpNames() {
		if i == 0 || name == "" {
			continue // skip whole-match and unnamed groups
		}
		// Find start/end indices for this group.
		start := m[2*i]
		end := m[2*i+1]
		if start >= 0 && end >= 0 {
			out[name] = channel[start:end]
		}
	}
	return out, true
}

// matchTemplate matches a channel against a template pattern like
// "$device:{device_id}:event" and returns the extracted variables.
func matchTemplate(pattern, channel string) (map[string]string, bool) {
	vars := extractTemplateVars(pattern)
	if len(vars) == 0 {
		if pattern == channel {
			return map[string]string{}, true
		}
		return nil, false
	}

	const sentinel = "\x00__SLOT__\x00"
	literal := pattern
	for _, v := range vars {
		key := "{" + v + "}"
		literal = strings.ReplaceAll(literal, key, sentinel)
	}

	parts := strings.Split(literal, sentinel)
	if !strings.HasPrefix(channel, parts[0]) || !strings.HasSuffix(channel, parts[len(parts)-1]) {
		return nil, false
	}

	// Guard against prefix + suffix overlapping (no room for variable values).
	if len(parts[0])+len(parts[len(parts)-1]) > len(channel) {
		return nil, false
	}

	remainder := channel[len(parts[0]):]
	remainder = remainder[:len(remainder)-len(parts[len(parts)-1])]

	inner := parts[1 : len(parts)-1]
	values := []string{}
	for _, lit := range inner {
		idx := strings.Index(remainder, lit)
		if idx < 0 {
			return nil, false
		}
		values = append(values, remainder[:idx])
		remainder = remainder[idx+len(lit):]
	}
	values = append(values, remainder)

	if len(values) != len(vars) {
		return nil, false
	}

	out := make(map[string]string, len(vars))
	for i, v := range vars {
		out[v] = values[i]
	}
	return out, true
}

func extractTemplateVars(pattern string) []string {
	var vars []string
	seen := map[string]bool{}
	rest := pattern
	for {
		start := strings.Index(rest, "{")
		if start < 0 {
			break
		}
		end := strings.Index(rest[start:], "}")
		if end < 0 {
			break
		}
		name := rest[start+1 : start+end]
		if name != "" && !seen[name] {
			seen[name] = true
			vars = append(vars, name)
		}
		rest = rest[start+end+1:]
	}
	return vars
}

// ---- subject rendering ----

func renderSubject(template string, extracted map[string]string, req *model.ProxyRequest) string {
	out := template
	out = strings.ReplaceAll(out, "{channel}", req.Channel)
	out = strings.ReplaceAll(out, "{user}", req.UserID)
	out = strings.ReplaceAll(out, "{client}", req.ClientID)
	out = strings.ReplaceAll(out, "{source}", string(req.Type))
	for k, v := range extracted {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

// isValidSubject performs cheap security checks on a generated NATS subject.
func isValidSubject(s string) bool {
	if s == "" {
		return false
	}
	if strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
		return false
	}
	if strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			return false
		}
		if r == '*' || r == '>' {
			return false
		}
	}
	return true
}

// ---- validation ----

func validateRoute(r Route) error {
	if r.Name == "" {
		return fmt.Errorf("route has empty name")
	}
	switch r.Match.Type {
	case MatchTypeExact, MatchTypePrefix, MatchTypeTemplate:
		if r.Match.Pattern == "" {
			return fmt.Errorf("route %q has empty match pattern", r.Name)
		}
	case MatchTypeRegex:
		if r.Match.Pattern == "" {
			return fmt.Errorf("route %q has empty match pattern", r.Name)
		}
		// Pre-compile to surface config errors early.
		if _, err := regexp.Compile(r.Match.Pattern); err != nil {
			return fmt.Errorf("route %q has invalid regex pattern %q: %w", r.Name, r.Match.Pattern, err)
		}
	default:
		return fmt.Errorf("route %q has unknown match type %q", r.Name, r.Match.Type)
	}
	if r.Target.Subject == "" {
		return fmt.Errorf("route %q has empty target subject", r.Name)
	}
	return nil
}
