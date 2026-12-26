package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path/filepath"
	"strings"
)

type MenuItem struct {
	Title    string     `json:"title"`
	Path     string     `json:"path"`
	Type     string     `json:"type"`
	Files    []MenuItem `json:"files,omitempty"`
	Filename string     `json:"filename,omitempty"`
}

// generateSideMenu returns the links of the plugin docs for the side menu, one group for each folder
func generateSideMenu(doctreeJson string, selectedTitle string, rootURL string) (string, error) {
	var root MenuItem
	if err := json.Unmarshal([]byte(doctreeJson), &root); err != nil {
		return "", err
	}

	var buffer bytes.Buffer
	// The overview comes first, although "index" is sorted after the numbered folders
	for _, item := range root.Files {
		if item.Title == "index" {
			writeMenuItem(&buffer, item, selectedTitle, rootURL)
		}
	}
	for _, item := range root.Files {
		if item.Title != "index" {
			writeMenuItem(&buffer, item, selectedTitle, rootURL)
		}
	}
	return buffer.String(), nil
}

// menuTitle returns the text of a page in the side menu
func menuTitle(title string) string {
	switch title {
	case "index":
		return "Overview"
	case "connector_plugin API":
		return "Library Reference"
	}
	return title
}

func writeMenuItem(buffer *bytes.Buffer, item MenuItem, selectedTitle string, rootURL string) {
	if item.Type == "folder" {
		open := ""
		for _, subItem := range item.Files {
			if subItem.Title == selectedTitle {
				open = " open"
			}
		}
		fmt.Fprintf(buffer, "<details%s><summary>%s<svg aria-hidden=\"true\"><use href=\"%s../../img/icons.svg#chevron-right\"/></svg></summary>\n<div>\n", open, html.EscapeString(item.Title), rootURL)
		for _, subItem := range item.Files {
			writeMenuItem(buffer, subItem, selectedTitle, rootURL)
		}
		buffer.WriteString("</div>\n</details>\n")
		return
	}

	filePath := item.Path
	if item.Filename != "" {
		filePath = strings.TrimSuffix(item.Filename, ".md") + ".html"
	}
	// Escapes the spaces in the names of the files
	link := url.URL{Path: filepath.ToSlash(filepath.Clean(rootURL + filePath))}
	current := ""
	if item.Title == selectedTitle {
		current = ` aria-current="page"`
	}
	fmt.Fprintf(buffer, "<a href=\"%s\"%s>%s</a>\n", link.String(), current, html.EscapeString(menuTitle(item.Title)))
}
