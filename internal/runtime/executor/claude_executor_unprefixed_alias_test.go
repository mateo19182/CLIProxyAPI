package executor

import "testing"

func TestClaudeMCPAliasResolverRestoresAliasWithoutServerPrefix(t *testing.T) {
	resolver := newClaudeMCPAliasResolver(map[string]string{
		"mcp__quiet_river__happy_read":  "read",
		"mcp__quiet_river__trash_write": "write",
		"mcp__quiet_river__same_search": "search",
		"mcp__loud_river__same_search":  "find",
		"mcp__github__open_issue":       "mcp__github__open_issue",
	})
	for name, want := range map[string]string{
		"happy_read":  "read",
		"trash_write": "write",
		"other_read":  "",
		"read":        "",
		"same_search": "",
		"open_issue":  "",
	} {
		got, matched, err := resolver.resolve(name)
		if err != nil || got != want || matched != (want != "") {
			t.Errorf("resolve(%q) = %q, %v, %v; want %q", name, got, matched, err, want)
		}
	}
}
