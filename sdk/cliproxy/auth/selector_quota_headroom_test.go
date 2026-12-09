package auth

import (
	"context"
	"strconv"
	"testing"
	"time"

	cliproxyexecutor "github.com/router-for-me/CLIProxyAPI/v8/sdk/cliproxy/executor"
)

func claudeAuthWithUsage(id, fiveHour, sevenDay string, fiveHourReset time.Time) *Auth {
	return &Auth{ID: id, Provider: "claude", Quota: QuotaState{Signals: map[string]string{
		"Anthropic-Ratelimit-Unified-5h-Utilization": fiveHour,
		"Anthropic-Ratelimit-Unified-5h-Reset":       strconv.FormatInt(fiveHourReset.Unix(), 10),
		"Anthropic-Ratelimit-Unified-7d-Utilization": sevenDay,
	}}}
}

func TestMostClaudeQuotaHeadroom(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	ids := func(auths []*Auth) []string {
		out := make([]string, 0, len(auths))
		for _, auth := range auths {
			out = append(out, auth.ID)
		}
		return out
	}
	tests := []struct {
		name  string
		auths []*Auth
		want  []string
	}{
		{"lowest 5h wins", []*Auth{
			claudeAuthWithUsage("a", "0.4", "0.1", later),
			claudeAuthWithUsage("b", "0.1", "0.9", later),
		}, []string{"b"}},
		{"5h tie falls back to 7d", []*Auth{
			claudeAuthWithUsage("a", "0.1", "0.5", later),
			claudeAuthWithUsage("b", "0.1", "0.2", later),
		}, []string{"b"}},
		{"full tie keeps all", []*Auth{
			claudeAuthWithUsage("a", "0.1", "0.2", later),
			claudeAuthWithUsage("b", "0.1", "0.2", later),
		}, []string{"a", "b"}},
		{"reset window counts as unused", []*Auth{
			claudeAuthWithUsage("a", "0.9", "0.1", now.Add(-time.Minute)),
			claudeAuthWithUsage("b", "0.1", "0.1", later),
		}, []string{"a"}},
		{"unobserved counts as unused", []*Auth{
			claudeAuthWithUsage("a", "0.1", "0.1", later),
			{ID: "b", Provider: "claude"},
		}, []string{"b"}},
		{"non-claude pool untouched", []*Auth{
			claudeAuthWithUsage("a", "0.9", "0.1", later),
			{ID: "b", Provider: "codex"},
		}, []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ids(mostClaudeQuotaHeadroom(tt.auths, now))
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestQuotaHeadroomNewSessionsPickEmptiestAndBoundSessionsStay(t *testing.T) {
	t.Parallel()

	weighted := &WeightedRoundRobinSelector{}
	weighted.PreferQuotaHeadroom.Store(true)
	selector := NewSessionAffinitySelector(weighted)
	defer selector.Stop()

	later := time.Now().Add(time.Hour)
	authA := claudeAuthWithUsage("auth-a", "0.5", "0.1", later)
	authB := claudeAuthWithUsage("auth-b", "0.2", "0.1", later)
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
