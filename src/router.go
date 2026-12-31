package main

import (
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/gorilla/csrf"
	"github.com/sofyan48/connector/mod/sshprox"
	"github.com/sofyan48/connector/mod/utils"
)

/*
	router.go

	This script holds the static resources router
	for the reverse proxy service

	If you are looking for reverse proxy handler, see Server.go in mod/dynamicproxy/
*/

// webDistFolder is the build output of the admin panel, see web/README.md
const webDistFolder = "web/dist"

func FSHandler(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The admin panel (source in web/app). It has its own login page, so it is public.
		// The data comes from the APIs, which require a login.
		if r.URL.Path == "/" {
			handleAdminPanel(w, r)
			return
		}
		if isOldPanelPath(r.URL.Path) {
			http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
			return
		}

		// Allow access to the public files without authentication
		if isPublicFilePath(r.URL.Path) {
			if isHTMLFilePath(r.URL.Path) {
				handleInjectHTML(w, r, r.URL.Path)
				return
			}
			handler.ServeHTTP(w, r)
			return
		}

		// Check authentication
		if !authAgent.CheckAuth(r) && requireAuth {
			redirectToLogin(w, r)
			return
		}

		//For Plugin Routing
		if strings.HasPrefix(r.URL.Path, "/plugin.ui/") {
			//Extract the plugin ID from the request path
			parts := strings.Split(r.URL.Path, "/")
			if len(parts) > 2 {
				//There is always a prefix slash, so [2] is the plugin ID
				pluginID := parts[2]
				pluginManager.HandlePluginUI(pluginID, w, r)
			} else {
				http.Error(w, "Invalid Usage", http.StatusInternalServerError)
			}
			return
		}

		//For WebSSH Routing
		//Example URL Path: /web.ssh/{{instance_uuid}}/*
		if strings.HasPrefix(r.URL.Path, "/web.ssh/") {
			requestPath := r.URL.Path
			parts := strings.Split(requestPath, "/")
			if !strings.HasSuffix(requestPath, "/") && len(parts) == 3 {
				http.Redirect(w, r, requestPath+"/", http.StatusTemporaryRedirect)
				return
			}
			if len(parts) > 2 {
				//Extract the instance ID from the request path
				instanceUUID := parts[2]
				//fmt.Println(instanceUUID)

				//Rewrite the url so the proxy knows how to serve stuffs
				r.URL, _ = sshprox.RewriteURL("/web.ssh/"+instanceUUID, r.RequestURI)
				webSshManager.HandleHttpByInstanceId(instanceUUID, w, r)
			} else {
				//fmt.Println(parts)
				http.Error(w, "Invalid Usage", http.StatusInternalServerError)
			}
			return
		}

		//Authenticated
		if isHTMLFilePath(r.URL.Path) {
			handleInjectHTML(w, r, r.URL.Path)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

// redirectToLogin sends a client without a session to the admin panel, which shows its login page
func redirectToLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/", http.StatusTemporaryRedirect)
}

// isOldPanelPath reports if the path was a page of the admin panel before it became a single page,
// so that bookmarks keep working
func isOldPanelPath(requestPath string) bool {
	switch requestPath {
	case "/index.html", "/login.html", "/reset.html":
		return true
	}
	return false
}

// webFiles returns the admin panel and the other static files, as built by "make web"
func webFiles() fs.FS {
	if *development_build && utils.FileExists(webDistFolder) {
		return os.DirFS(webDistFolder)
	}
	files, err := fs.Sub(webres, webDistFolder)
	if err != nil {
		panic("Failed to open the embedded resources: " + err.Error())
	}
	return files
}

// handleAdminPanel serves the page of the admin panel
func handleAdminPanel(w http.ResponseWriter, r *http.Request) {
	if !adminPanelExists() {
		http.Error(w, "The admin panel is not part of this build. Run \"make build\" in src/ to build Connector with it.", http.StatusServiceUnavailable)
		return
	}
	handleInjectHTML(w, r, "/")
}

func adminPanelExists() bool {
	_, err := fs.Stat(webFiles(), "index.html")
	return err == nil
}

// isPublicFilePath reports if a file can be loaded without authentication:
// /assets/*, /script/*, /img/public/* and /favicon.png
func isPublicFilePath(requestPath string) bool {
	//Encoded dots (%2e%2e) are not resolved by the mux, so "/script/../index.html" can end up here
	for _, segment := range strings.Split(requestPath, "/") {
		if segment == ".." {
			return false
		}
	}

	return strings.HasPrefix(requestPath, "/script/") ||
		strings.HasPrefix(requestPath, "/img/public/") ||
		strings.HasPrefix(requestPath, "/assets/") ||
		requestPath == "/favicon.png"
}

func isHTMLFilePath(requestURI string) bool {
	return strings.HasSuffix(requestURI, ".html") || strings.HasSuffix(requestURI, "/")
}

// Serve the html file with template token injected
func handleInjectHTML(w http.ResponseWriter, r *http.Request, relativeFilepath string) {
	// Read the HTML file
	if strings.HasSuffix(relativeFilepath, "/") {
		relativeFilepath = relativeFilepath + "index.html"
	}
	content, err := fs.ReadFile(webFiles(), strings.TrimPrefix(relativeFilepath, "/"))
	if err != nil {
		SystemWideLogger.Println("Load web file failed: ", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	// Convert the file content to a string
	htmlContent := string(content)

	//Defeine the system template for this request
	templateStrings := map[string]string{
		".csrfToken": csrf.Token(r),
	}

	// Replace template tokens in the HTML content
	for key, value := range templateStrings {
		placeholder := "{{" + key + "}}"
		htmlContent = strings.ReplaceAll(htmlContent, placeholder, value)
	}

	// Write the modified HTML content to the response
	w.Header().Set("Content-Type", "text/html")
	//The token only fits the cookie of this response
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(htmlContent))
}
