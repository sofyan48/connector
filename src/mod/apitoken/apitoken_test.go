package apitoken

import (
	"strings"
	"testing"
)

// Tokens created before the prefix changed keep working
func TestOldPrefix(t *testing.T) {
	var saved []Token
	options := Options{Prefix: "old_", Rate: 1, Burst: 1, Save: func(tokens []Token) error {
		saved = tokens
		return nil
	}}
	oldSecret, err := New(nil, options).Create("old", 0)
	if err != nil {
		t.Fatal(err)
	}

	options.Prefix = "new_"
	store := New(saved, options)
	newSecret, err := store.Create("new", 0)
	if err != nil || !strings.HasPrefix(newSecret, "new_") {
		t.Fatalf("no token with the new prefix: %v", err)
	}
	for name, secret := range map[string]string{"old": oldSecret, "new": newSecret} {
		if token, allowed, err := store.Verify(secret); err != nil || !allowed || token.Name != name {
			t.Errorf("%s token rejected: %v", name, err)
		}
	}
}
