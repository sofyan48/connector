package dynamicproxy

import (
	"encoding/json"
	"testing"
)

// The admin panel reads the proxy status from the marshalled router. A single exported
// field that JSON does not support (such as a func) makes that fail.
func TestRouterCanBeMarshalled(t *testing.T) {
	if _, err := json.Marshal(&Router{Option: &RouterOption{}}); err != nil {
		t.Fatal(err)
	}
}
