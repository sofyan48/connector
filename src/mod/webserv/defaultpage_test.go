package webserv

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateDefaultPage(t *testing.T) {
	former, err := os.ReadFile("testdata/zoraxy_index.html")
	if err != nil {
		t.Fatal(err)
	}
	former = bytes.ReplaceAll(former, []byte("\r\n"), []byte("\n"))
	current, err := templates.ReadFile("templates/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if isFormerDefaultPage(current) {
		t.Error("the current page would be replaced at every start")
	}

	for _, test := range []struct {
		name    string
		content []byte
		updated bool
	}{
		{"former default page", former, true},
		{"former default page with Windows line ends", bytes.ReplaceAll(former, []byte("\n"), []byte("\r\n")), true},
		{"changed default page", bytes.Replace(former, []byte("Welcome"), []byte("Hi"), 1), false},
		{"page of the user", []byte("<h1>My website</h1>"), false},
		{"current page", current, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "html", "index.html")
			os.Mkdir(filepath.Dir(path), 0775)
			if err := os.WriteFile(path, test.content, 0664); err != nil {
				t.Fatal(err)
			}
			updated, err := updateDefaultPage(root)
			if err != nil || updated != test.updated {
				t.Fatalf("got updated %t, error %v", updated, err)
			}
			want := test.content
			if test.updated {
				want = current
			}
			if got, _ := os.ReadFile(path); !bytes.Equal(got, want) {
				t.Error("unexpected page after the update")
			}
		})
	}

	root := t.TempDir()
	if updated, err := updateDefaultPage(root); updated || err != nil {
		t.Errorf("without a page: got updated %t, error %v", updated, err)
	}
	if _, err := os.Stat(filepath.Join(root, "html")); !os.IsNotExist(err) {
		t.Error("a removed page was created again")
	}
}
