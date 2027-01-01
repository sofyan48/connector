package builtinpage

import (
	"bytes"
	"testing"
)

func TestBuild(t *testing.T) {
	got := Build([]byte("<head><!--style--></head><div><!--mark--> Connector {{status_code}}</div>"))
	if !bytes.HasPrefix(got, []byte("<head><style>\n")) || !bytes.Contains(got, []byte("</style></head><div><svg")) ||
		!bytes.HasSuffix(got, []byte("</svg> Connector {{status_code}}</div>")) {
		t.Errorf("unexpected page: %s", got)
	}
	if page := []byte("<h1>Custom page</h1>"); !bytes.Equal(Build(page), page) {
		t.Error("a page without placeholders was changed")
	}
	//Would be taken for an action of html/template or a placeholder of the error pages
	if bytes.Contains(style, []byte("{{")) || bytes.Contains(style, []byte("}}")) {
		t.Error("the style must not contain double braces")
	}
}
