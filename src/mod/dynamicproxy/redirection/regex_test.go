package redirection

import "testing"

func TestRegexRules(t *testing.T) {
	table, err := NewRuleTable(t.TempDir(), true, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(url string, want bool) {
		t.Helper()
		for range 2 { //Compiled and cached
			if got := table.MatchRedirectRule(url) != nil; got != want {
				t.Errorf("%s: got %v", url, got)
			}
		}
	}
	table.AddRedirectRule(`^a\.example\.com/[0-9]+$`, "b.example.com", false, 307, false, "all")
	table.AddRedirectRule(`(`, "b.example.com", false, 307, false, "all") //Invalid, never matches
	check("a.example.com/12", true)
	check("a.example.com/x", false)
	table.EditRedirectRule(`^a\.example\.com/[0-9]+$`, `^a\.example\.com/x$`, "b.example.com", false, 307, false, "all")
	check("a.example.com/12", false)
	check("a.example.com/x", true)
	table.DeleteRedirectRule(`^a\.example\.com/x$`)
	check("a.example.com/x", false)
}
