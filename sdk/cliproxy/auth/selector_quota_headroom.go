package auth

import (
	"math"
	"strconv"
	"strings"
	"time"
)

type claudeQuotaUsage struct{ fiveHour, sevenDay float64 }

// mostClaudeQuotaHeadroom keeps the Claude auths with the lowest 5h utilization, then the lowest
// 7d utilization; weighted rotation then spreads ties. Mixed or non-Claude pools pass through.
func mostClaudeQuotaHeadroom(auths []*Auth, now time.Time) []*Auth {
	if len(auths) < 2 {
		return auths
	}
	for _, auth := range auths {
		if auth == nil || !strings.EqualFold(strings.TrimSpace(auth.Provider), "claude") {
			return auths
		}
	}
	best := make([]*Auth, 0, len(auths))
	var bestUsage claudeQuotaUsage
	for _, auth := range auths {
		usage := claudeQuotaUsage{
			fiveHour: claudeWindowUtilization(auth.Quota.Signals, "5h", now),
			sevenDay: claudeWindowUtilization(auth.Quota.Signals, "7d", now),
		}
		switch {
		case len(best) == 0 || usage.fiveHour < bestUsage.fiveHour ||
			(usage.fiveHour == bestUsage.fiveHour && usage.sevenDay < bestUsage.sevenDay):
			best = append(best[:0], auth)
			bestUsage = usage
		case usage == bestUsage:
			best = append(best, auth)
		}
	}
	return best
}

// claudeWindowUtilization treats an unobserved window, or one past its reset, as unused.
func claudeWindowUtilization(signals map[string]string, window string, now time.Time) float64 {
	prefix := "Anthropic-Ratelimit-Unified-" + window + "-"
	if reset, errReset := strconv.ParseInt(strings.TrimSpace(signals[prefix+"Reset"]), 10, 64); errReset == nil && now.Unix() >= reset {
		return 0
	}
	utilization, errParse := strconv.ParseFloat(strings.TrimSpace(signals[prefix+"Utilization"]), 64)
	if errParse != nil || math.IsNaN(utilization) || math.IsInf(utilization, 0) {
		return 0
	}
	return utilization
}
