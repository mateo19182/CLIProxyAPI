package auth

import (
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	// claudeFiveHourCap keeps new sessions off accounts close to their 5h limit unless all are.
	claudeFiveHourCap = 0.8
	// claudeWeeklyPaceBand lets accounts within this much of the best weekly pace share sessions.
	claudeWeeklyPaceBand = 0.05
	claudeWeeklyWindow   = 7 * 24 * time.Hour
)

// mostClaudeQuotaHeadroom keeps the Claude auths with the most weekly quota left per day until
// their weekly reset, so quota about to expire is used first; weighted rotation spreads the band.
// Accounts at the 5h cap are skipped unless all are. Mixed or non-Claude pools pass through.
func mostClaudeQuotaHeadroom(auths []*Auth, now time.Time) []*Auth {
	if len(auths) < 2 {
		return auths
	}
	for _, auth := range auths {
		if auth == nil || !strings.EqualFold(strings.TrimSpace(auth.Provider), "claude") {
			return auths
		}
	}
	pool := make([]*Auth, 0, len(auths))
	for _, auth := range auths {
		if used, _ := claudeWindowUsage(auth.Quota.Signals, "5h", now); used < claudeFiveHourCap {
			pool = append(pool, auth)
		}
	}
	if len(pool) == 0 {
		pool = auths
	}
	paces := make([]float64, len(pool))
	best := math.Inf(-1)
	for i, auth := range pool {
		paces[i] = claudeWeeklyPace(auth.Quota.Signals, now)
		best = math.Max(best, paces[i])
	}
	out := make([]*Auth, 0, len(pool))
	for i, auth := range pool {
		if paces[i] >= best-claudeWeeklyPaceBand {
			out = append(out, auth)
		}
	}
	return out
}

// claudeWeeklyPace is the weekly quota fraction left per day until the weekly reset.
func claudeWeeklyPace(signals map[string]string, now time.Time) float64 {
	used, reset := claudeWindowUsage(signals, "7d", now)
	left := reset.Sub(now)
	if reset.IsZero() {
		left = claudeWeeklyWindow
	}
	days := math.Max(left.Hours(), 1) / 24
	return math.Max(1-used, 0) / days
}

// claudeWindowUsage returns utilization and reset time; an unobserved window, or one past its
// reset, counts as unused with an unknown reset.
func claudeWindowUsage(signals map[string]string, window string, now time.Time) (float64, time.Time) {
	prefix := "Anthropic-Ratelimit-Unified-" + window + "-"
	var reset time.Time
	if unix, errReset := strconv.ParseInt(strings.TrimSpace(signals[prefix+"Reset"]), 10, 64); errReset == nil {
		if reset = time.Unix(unix, 0); !now.Before(reset) {
			return 0, time.Time{}
		}
	}
	used, errParse := strconv.ParseFloat(strings.TrimSpace(signals[prefix+"Utilization"]), 64)
	if errParse != nil || math.IsNaN(used) || math.IsInf(used, 0) {
		return 0, reset
	}
	return used, reset
}
