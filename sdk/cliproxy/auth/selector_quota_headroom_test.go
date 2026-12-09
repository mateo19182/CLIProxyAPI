package auth

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func claudeAuthWithUsage(id, fiveHour, weekly string, weeklyReset time.Time) *Auth {
	return &Auth{ID: id, Provider: "claude", Quota: QuotaState{Signals: map[string]string{
		"Anthropic-Ratelimit-Unified-5h-Utilization": fiveHour,
		"Anthropic-Ratelimit-Unified-5h-Reset":       strconv.FormatInt(weeklyReset.Add(-time.Hour).Unix(), 10),
		"Anthropic-Ratelimit-Unified-7d-Utilization": weekly,
		"Anthropic-Ratelimit-Unified-7d-Reset":       strconv.FormatInt(weeklyReset.Unix(), 10),
	}}}
}

func TestMostClaudeQuotaHeadroom(t *testing.T) {
	now := time.Now()
	days := func(n float64) time.Time { return now.Add(time.Duration(n * 24 * float64(time.Hour))) }
	tests := []struct {
		name  string
		auths []*Auth
		want  []string
	}{
		{"weekly quota about to reset wins", []*Auth{
			claudeAuthWithUsage("soon", "0.03", "0.27", days(1.6)),
			claudeAuthWithUsage("fresh", "0.01", "0.00", days(7)),
		}, []string{"soon"}},
		{"less weekly used wins at equal reset", []*Auth{
			claudeAuthWithUsage("a", "0.01", "0.50", days(3)),
			claudeAuthWithUsage("b", "0.01", "0.20", days(3)),
		}, []string{"b"}},
		{"close paces share", []*Auth{
			claudeAuthWithUsage("a", "0.01", "0.10", days(5)),
			claudeAuthWithUsage("b", "0.01", "0.00", days(7)),
		}, []string{"a", "b"}},
		{"5h cap skips account", []*Auth{
			claudeAuthWithUsage("hot", "0.85", "0.10", days(1)),
			claudeAuthWithUsage("cool", "0.10", "0.10", days(6)),
		}, []string{"cool"}},
		{"all at 5h cap keeps ranking", []*Auth{
			claudeAuthWithUsage("a", "0.90", "0.10", days(1)),
			claudeAuthWithUsage("b", "0.95", "0.10", days(6)),
		}, []string{"a"}},
		{"unobserved counts as a fresh week", []*Auth{
			claudeAuthWithUsage("a", "0.01", "0.50", days(6)),
			{ID: "b", Provider: "claude"},
		}, []string{"b"}},
		{"weekly past reset counts as fresh", []*Auth{
			claudeAuthWithUsage("a", "0.01", "0.95", days(-0.1)),
			claudeAuthWithUsage("b", "0.01", "0.50", days(6)),
		}, []string{"a"}},
		{"non-claude pool untouched", []*Auth{
			claudeAuthWithUsage("a", "0.90", "0.90", days(6)),
			{ID: "b", Provider: "codex"},
		}, []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, auth := range mostClaudeQuotaHeadroom(tt.auths, now) {
				got = append(got, auth.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestQuotaHeadroomNewSessionsPickBestPaceAndBoundSessionsStay(t *testing.T) {
	t.Parallel()

	weighted := &WeightedRoundRobinSelector{}
	weighted.PreferQuotaHeadroom.Store(true)
	selector := NewSessionAffinitySelector(weighted)
	defer selector.Stop()

	now := time.Now()
	authA := claudeAuthWithUsage("auth-a", "0.1", "0.5", now.Add(6*24*time.Hour))
	authB := claudeAuthWithUsage("auth-b", "0.1", "0.3", now.Add(24*time.Hour))
	auths := []*Auth{authA, authB}
	session := func(id string) cliproxyexecutor.Options {
		return cliproxyexecutor.Options{OriginalRequest: []byte(`{"metadata":{"user_id":"user_xxx_account__session_` + id + `"}}`)}
	}

	first, errFirst := selector.Pick(context.Background(), "claude", "claude-3", session("one"), auths)
	if errFirst != nil || first.ID != authB.ID {
		t.Fatalf("new session Pick() = %v, %v; want %q", first, errFirst, authB.ID)
	}

	authB.Quota.Signals["Anthropic-Ratelimit-Unified-5h-Utilization"] = "0.9"
	again, errAgain := selector.Pick(context.Background(), "claude", "claude-3", session("one"), auths)
	if errAgain != nil || again.ID != authB.ID {
		t.Fatalf("bound session Pick() = %v, %v; want sticky %q", again, errAgain, authB.ID)
	}
	second, errSecond := selector.Pick(context.Background(), "claude", "claude-3", session("two"), auths)
	if errSecond != nil || second.ID != authA.ID {
		t.Fatalf("second session Pick() = %v, %v; want %q", second, errSecond, authA.ID)
	}
}
