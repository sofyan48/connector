package captcha

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRenderChallenge(t *testing.T) {
	for _, test := range []struct {
		name   string
		config Config
		want   string
	}{
		{"turnstile", Config{Provider: ProviderCloudflare, SiteKey: "site-key"}, `class="cf-turnstile" data-sitekey="site-key"`},
		{"recaptcha v2", Config{Provider: ProviderGoogle, SiteKey: "site-key", RecaptchaVersion: "v2"}, `class="g-recaptcha" data-sitekey="site-key"`},
		{"recaptcha v3", Config{Provider: ProviderGoogle, SiteKey: "site-key", RecaptchaVersion: "v3"}, `api.js?render=site-key`},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			RenderChallenge(recorder, httptest.NewRequest("GET", "/", nil), &test.config, "<b>.example.com", "")
			page := recorder.Body.String()
			for _, want := range []string{test.want, "<style>", "--accent: #8cc6fb", "&lt;b&gt;.example.com</h1>", "connector", "captcha", `id="status"`} {
				if !strings.Contains(page, want) {
					t.Errorf("the page does not have %q", want)
				}
			}
			if strings.Contains(page, "<!--") || strings.Contains(page, "ZgotmplZ") || strings.Contains(page, "<b>.example.com") {
				t.Error("the page is not rendered correctly")
			}
		})
	}
}
