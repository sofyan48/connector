package threatdetect

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sofyan48/connector/mod/dynamicproxy/secevents"
)

func TestScriptConsoleThreat(t *testing.T) {
	send := func(script string, config Config) []Threat {
		r := httptest.NewRequest("POST", "/scriptText", strings.NewReader(url.Values{"script": {script}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		found := []Threat{}
		for _, threat := range inspect(t, r, response("text/plain", "42"), config) {
			if threat.Rule == "Script console" {
				found = append(found, threat)
			}
		}
		return found
	}
	if got := send("println(7*6)", Config{BanAttackers: true}); len(got) != 1 || got[0].Critical || got[0].Ban || got[0].Probe == "" || got[0].Response == nil {
		t.Errorf("test script: got %+v", got)
	}
	if got := send("println(new File('/etc/passwd').text)", Config{BanAttackers: true}); len(got) != 1 || !got[0].Critical || !got[0].Ban {
		t.Errorf("attack: got %+v", got)
	}
	if got := send("println(new File('/etc/passwd').text)", Config{}); len(got) != 1 || got[0].Ban {
		t.Errorf("attack without bans: got %+v", got)
	}
	if got := send("println(7*6)", Config{ExcludedRules: []string{ruleConsole}}); len(got) != 0 {
		t.Errorf("excluded: got %+v", got)
	}
	if got := send("Jenkins.instance.getAllItems(Job).each { println(it.fullName) }", Config{}); len(got) != 0 {
		t.Errorf("script of an administrator: got %+v", got)
	}
}

func TestDatabaseDumpLeak(t *testing.T) {
	for _, test := range []struct {
		method, path, contentType string
		status                    int
		config                    Config
		want                      bool
	}{
		{"GET", "/db/app.sql.gz", "application/gzip", 200, Config{}, true},
		{"GET", "/db/app.sql.gz", "application/gzip", 206, Config{}, true},
		{"GET", "/db/app.sql.gz", "application/gzip", 404, Config{}, false},
		{"HEAD", "/db/app.sql.gz", "application/gzip", 200, Config{}, false},
		{"GET", "/db/app.sql.gz", "text/html; charset=utf-8", 200, Config{}, false},
		{"GET", "/report.pdf", "application/pdf", 200, Config{}, false},
		{"GET", "/db/app.sql.gz", "application/gzip", 200, Config{ExcludedRules: []string{ruleDump}}, false},
	} {
		res := response(test.contentType, "data")
		res.StatusCode = test.status
		got := false
		for _, threat := range inspect(t, httptest.NewRequest(test.method, test.path, nil), res, test.config) {
			if threat.Rule == "Database dump" {
				got = threat.Outgoing && threat.Critical && threat.Sent != (*secevents.Request)(nil)
			}
		}
		if got != test.want {
			t.Errorf("%+v: got %v", test, got)
		}
	}
	if err := (Config{Mode: ModePreview, ExcludedRules: []string{ruleDump, ruleConsole}}).Validate(); err != nil {
		t.Error(err)
	}
}
