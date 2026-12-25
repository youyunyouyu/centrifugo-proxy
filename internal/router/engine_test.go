package router

import (
	"testing"

	"centrifugo-proxy/internal/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newPublishRequest(channel string, extras ...func(*model.ProxyRequest)) *model.ProxyRequest {
	req := &model.ProxyRequest{Type: model.TypePublish, Channel: channel, UserID: "u1", ClientID: "c1"}
	for _, f := range extras {
		f(req)
	}
	return req
}

func TestExactMatch(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name:     "device-event",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    Match{Type: MatchTypeExact, Pattern: "$device:394:event"},
		Target:   Target{Subject: "device.394.event"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, results := engine.Subjects(req)

	assert.Equal(t, []string{"device.394.event"}, subjects)
	require.Len(t, results, 1)
	assert.Equal(t, "device-event", results[0].RouteName)
}

func TestExactNoMatch(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name: "r1", Enabled: true, Source: "publish", Priority: 100,
		Match:  Match{Type: MatchTypeExact, Pattern: "$device:394:event"},
		Target: Target{Subject: "device.394.event"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:500:event")
	subjects, _ := engine.Subjects(req)
	assert.Empty(t, subjects)
}

func TestPrefixMatch(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name:     "device-all",
		Enabled:  true,
		Source:   "publish",
		Priority: 10,
		Match:    Match{Type: MatchTypePrefix, Pattern: "$device:"},
		Target:   Target{Subject: "centrifugo.device.{channel}"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"centrifugo.device.$device:394:event"}, subjects)
}

func TestTemplateMatchAndVariables(t *testing.T) {
	routes := []Route{{
		Name:     "device-event",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    Match{Type: MatchTypeTemplate, Pattern: "$device:{device_id}:event"},
		Target:   Target{Subject: "device.{device_id}.event"},
	}, {
		Name:     "device-cmd",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    Match{Type: MatchTypeTemplate, Pattern: "$device:{device_id}:cmd"},
		Target:   Target{Subject: "device.{device_id}.cmd"},
	}}

	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"device.394.event"}, subjects)

	req2 := newPublishRequest("$device:500:cmd")
	subjects2, _ := engine.Subjects(req2)
	assert.Equal(t, []string{"device.500.cmd"}, subjects2)
}

func TestTemplateNoMatch(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name: "r1", Enabled: true, Source: "publish", Priority: 100,
		Match:  Match{Type: MatchTypeTemplate, Pattern: "$device:{device_id}:event"},
		Target: Target{Subject: "device.{device_id}.event"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:cmd") // suffix wrong
	subjects, _ := engine.Subjects(req)
	assert.Empty(t, subjects)
}

func TestSubjectBuiltInVariables(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name: "r1", Enabled: true, Source: "publish", Priority: 100,
		Match:  Match{Type: MatchTypeExact, Pattern: "$device:394:event"},
		Target: Target{Subject: "{source}.{user}.{client}.{channel}"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"publish.u1.c1.$device:394:event"}, subjects)
}

func TestPriorityOrderFirstMatchWins(t *testing.T) {
	routes := []Route{
		{Name: "low", Enabled: true, Source: "publish", Priority: 10,
			Match:           Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target:          Target{Subject: "low.{channel}"},
			ContinueOnMatch: true},
		{Name: "high", Enabled: true, Source: "publish", Priority: 100,
			Match:           Match{Type: MatchTypeTemplate, Pattern: "$device:{device_id}:event"},
			Target:          Target{Subject: "high.{device_id}.event"},
			ContinueOnMatch: false},
	}
	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, results := engine.Subjects(req)

	// high fires first (priority 100 > 10), continue_on_match=false stops.
	assert.Equal(t, []string{"high.394.event"}, subjects)
	require.Len(t, results, 1)
	assert.Equal(t, "high", results[0].RouteName)
}

func TestContinueOnMatchFanout(t *testing.T) {
	routes := []Route{
		{Name: "specific", Enabled: true, Source: "publish", Priority: 100,
			Match:           Match{Type: MatchTypeTemplate, Pattern: "$device:{device_id}:event"},
			Target:          Target{Subject: "main.{device_id}.event"},
			ContinueOnMatch: true},
		{Name: "fallback", Enabled: true, Source: "publish", Priority: 10,
			Match:           Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target:          Target{Subject: "audit.{channel}"},
			ContinueOnMatch: false},
	}
	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, results := engine.Subjects(req)

	// both fire — specific continues, fallback stops.
	assert.Contains(t, subjects, "main.394.event")
	assert.Contains(t, subjects, "audit.$device:394:event")
	require.Len(t, results, 2)
}

func TestDisabledRoutesSkipped(t *testing.T) {
	routes := []Route{
		{Name: "enabled", Enabled: true, Source: "publish", Priority: 100,
			Match:  Match{Type: MatchTypeExact, Pattern: "$device:394:event"},
			Target: Target{Subject: "device.394.event"}},
		{Name: "disabled", Enabled: false, Source: "publish", Priority: 50,
			Match:  Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target: Target{Subject: "should.not.fire"}},
	}
	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"device.394.event"}, subjects)
}

func TestSourceFilter(t *testing.T) {
	routes := []Route{
		{Name: "only-publish", Enabled: true, Source: "publish", Priority: 100,
			Match:  Match{Type: MatchTypeExact, Pattern: "ch1"},
			Target: Target{Subject: "ch1.subj"}},
	}
	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	// Request with source "map_publish" should NOT fire "only-publish".
	req := &model.ProxyRequest{Type: model.TypeMapPublish, Channel: "ch1"}
	subjects, _ := engine.Subjects(req)
	assert.Empty(t, subjects)

	// But when source is empty it should fire (broadcast).
	engineAny, _ := NewEngine([]Route{{
		Name: "any", Enabled: true, Source: "", Priority: 100,
		Match:  Match{Type: MatchTypeExact, Pattern: "ch1"},
		Target: Target{Subject: "ch1.subj"},
	}}, DefaultConfig())

	reqMap := &model.ProxyRequest{Type: model.TypeMapPublish, Channel: "ch1"}
	subjectsAny, _ := engineAny.Subjects(reqMap)
	assert.Equal(t, []string{"ch1.subj"}, subjectsAny)
}

func TestDeduplication(t *testing.T) {
	routes := []Route{
		{Name: "dup1", Enabled: true, Source: "publish", Priority: 100,
			Match:           Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target:          Target{Subject: "same.subject"},
			ContinueOnMatch: true},
		{Name: "dup2", Enabled: true, Source: "publish", Priority: 50,
			Match:           Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target:          Target{Subject: "same.subject"},
			ContinueOnMatch: false},
	}
	cfg := DefaultConfig()
	cfg.Dedupe = true

	engine, err := NewEngine(routes, cfg)
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"same.subject"}, subjects) // deduplicated

	cfg.Dedupe = false
	engineNoDedupe, _ := NewEngine(routes, cfg)
	subjects2, _ := engineNoDedupe.Subjects(req)
	assert.Len(t, subjects2, 2)
}

func TestMaxFanoutLimit(t *testing.T) {
	routes := []Route{
		{Name: "a", Enabled: true, Source: "publish", Priority: 100,
			Match:  Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target: Target{Subject: "a"}, ContinueOnMatch: true},
		{Name: "b", Enabled: true, Source: "publish", Priority: 90,
			Match:  Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target: Target{Subject: "b"}, ContinueOnMatch: true},
		{Name: "c", Enabled: true, Source: "publish", Priority: 80,
			Match:  Match{Type: MatchTypePrefix, Pattern: "$device:"},
			Target: Target{Subject: "c"}, ContinueOnMatch: true},
	}
	cfg := DefaultConfig()
	cfg.MaxFanout = 2

	engine, err := NewEngine(routes, cfg)
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event")
	subjects, _ := engine.Subjects(req)
	assert.Len(t, subjects, 2) // capped at MaxFanout
}

func TestSubjectWildcardRejected(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name: "bad", Enabled: true, Source: "publish", Priority: 100,
		Match:  Match{Type: MatchTypeExact, Pattern: "$device:394:event"},
		Target: Target{Subject: "device.{user}.>"}, // user is controlled input
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("$device:394:event", func(r *model.ProxyRequest) { r.UserID = "admin>" })
	subjects, _ := engine.Subjects(req)
	assert.Empty(t, subjects, "wildcard-injected subject must be rejected")
}

func TestValidation(t *testing.T) {
	bad := []struct {
		name  string
		route Route
	}{
		{"empty name", Route{Source: "publish", Match: Match{Type: MatchTypeExact, Pattern: "x"}, Target: Target{Subject: "y"}}},
		{"unknown match type", Route{Name: "r", Source: "publish", Match: Match{Type: "weird", Pattern: "x"}, Target: Target{Subject: "y"}}},
		{"empty pattern", Route{Name: "r", Source: "publish", Match: Match{Type: MatchTypeExact, Pattern: ""}, Target: Target{Subject: "y"}}},
		{"empty target", Route{Name: "r", Source: "publish", Match: Match{Type: MatchTypeExact, Pattern: "x"}, Target: Target{Subject: ""}}},
	}

	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewEngine([]Route{{Enabled: true, Match: tt.route.Match, Target: tt.route.Target, Source: tt.route.Source, Name: tt.route.Name}}, DefaultConfig())
			assert.Error(t, err)
		})
	}
}

func TestMatchTemplateWithAdjacentLiterals(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name: "r1", Enabled: true, Source: "publish", Priority: 100,
		Match:  Match{Type: MatchTypeTemplate, Pattern: "chat_{room}_{id}_v2"},
		Target: Target{Subject: "rooms.{room}.{id}"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("chat_general_42_v2")
	subjects, _ := engine.Subjects(req)
	assert.Equal(t, []string{"rooms.general.42"}, subjects)

	// Mismatch — pattern suffix _v3 should not match.
	req2 := newPublishRequest("chat_general_42_v3")
	subjects2, _ := engine.Subjects(req2)
	assert.Empty(t, subjects2)
}

func TestRegexMatch(t *testing.T) {
	engine, err := NewEngine([]Route{{
		Name:     "device-event-regex",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    Match{Type: MatchTypeRegex, Pattern: `^\$device:(?P<device_id>\d+):event$`},
		Target:   Target{Subject: "device.{device_id}.event"},
	}}, DefaultConfig())
	require.NoError(t, err)

	// Match — numeric device_id extracted.
	req := newPublishRequest("$device:394:event")
	subjects, results := engine.Subjects(req)
	require.Len(t, subjects, 1)
	assert.Equal(t, "device.394.event", subjects[0])
	require.Len(t, results, 1)
	assert.Equal(t, "394", results[0].Extracted["device_id"])

	// No match — device_id is not numeric.
	req2 := newPublishRequest("$device:abc:event")
	subjects2, _ := engine.Subjects(req2)
	assert.Empty(t, subjects2)

	// No match — wrong suffix.
	req3 := newPublishRequest("$device:394:cmd")
	subjects3, _ := engine.Subjects(req3)
	assert.Empty(t, subjects3)
}

func TestRegexNoNamedGroup(t *testing.T) {
	// Regex without named groups still matches but extracts nothing.
	engine, err := NewEngine([]Route{{
		Name:     "exact-regex",
		Enabled:  true,
		Source:   "publish",
		Priority: 100,
		Match:    Match{Type: MatchTypeRegex, Pattern: `^chat:\w+$`},
		Target:   Target{Subject: "chat.{channel}"},
	}}, DefaultConfig())
	require.NoError(t, err)

	req := newPublishRequest("chat:general")
	subjects, results := engine.Subjects(req)
	require.Len(t, subjects, 1)
	assert.Equal(t, "chat.chat:general", subjects[0])
	require.Len(t, results, 1)
	assert.Empty(t, results[0].Extracted)
}

func TestRegexValidation(t *testing.T) {
	// Invalid regex is rejected at route load time.
	_, err := NewEngine([]Route{{
		Name:     "broken",
		Enabled:  true,
		Priority: 100,
		Match:    Match{Type: MatchTypeRegex, Pattern: `[unclosed`},
		Target:   Target{Subject: "x"},
	}}, DefaultConfig())
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid regex")

	// Empty pattern is rejected.
	_, err = NewEngine([]Route{{
		Name:     "empty-re",
		Enabled:  true,
		Priority: 100,
		Match:    Match{Type: MatchTypeRegex, Pattern: ""},
		Target:   Target{Subject: "x"},
	}}, DefaultConfig())
	assert.Error(t, err)
}

func TestRoutesReturnsSortedList(t *testing.T) {
	routes := []Route{
		{Name: "low", Enabled: true, Source: "publish", Priority: 10, Match: Match{Type: MatchTypeExact, Pattern: "a"}, Target: Target{Subject: "x"}},
		{Name: "high", Enabled: true, Source: "publish", Priority: 100, Match: Match{Type: MatchTypeExact, Pattern: "b"}, Target: Target{Subject: "y"}},
	}
	engine, err := NewEngine(routes, DefaultConfig())
	require.NoError(t, err)

	list := engine.Routes()
	require.Len(t, list, 2)
	assert.Equal(t, "high", list[0].Name) // priority 100
	assert.Equal(t, "low", list[1].Name)  // priority 10
}
