package errorpage

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// Anything that the browser would load from another server
var externalResource = regexp.MustCompile(`(?i)(<link|<script|<img|@import|url\()[^>]*//`)

func TestBuiltinPages(t *testing.T) {
	for _, info := range actions {
		t.Run(string(info.ID), func(t *testing.T) {
			recorder := httptest.NewRecorder()
			var manager *Manager //Serves the built-in pages
			manager.ServeErrorPage(recorder, info.ID, 0)
			page := recorder.Body.String()
			if !strings.Contains(page, "<style>") || strings.Contains(page, "<!--") || strings.Contains(page, "{{") {
				t.Error("the page is not complete")
			}
			if !strings.Contains(page, "<title>"+recorder.Result().Status[:3]+" - ") {
				t.Errorf("the title does not have the status %d", recorder.Code)
			}
			if found := externalResource.FindString(page); found != "" {
				t.Errorf("the page loads something from another server: %s", found)
			}
		})
	}
}
