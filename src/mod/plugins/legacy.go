package plugins

import (
	"encoding/json"
	"net/http"

	connectorPlugin "github.com/sofyan48/connector/mod/plugins/connector_plugin"
)

/*
	legacy.go

	Plugins are separate programs with their own copy of the plugin library.
	Plugins built with the library of Zoraxy only know the names below, so
	Connector uses them in addition to its own names.
*/

const (
	headerPrefix       = "X-Connector-"
	legacyHeaderPrefix = "X-Zoraxy-"
)

// pluginHeader returns a header for requests to a plugin, with the current and the legacy name
func pluginHeader(name string, value string) [][]string {
	return [][]string{
		{headerPrefix + name, value},
		{legacyHeaderPrefix + name, value},
	}
}

// setPluginHeader sets a header of a request to a plugin, with the current and the legacy name
func setPluginHeader(header http.Header, name string, value string) {
	for _, h := range pluginHeader(name, value) {
		header.Set(h[0], h[1])
	}
}

// getPluginHeader reads a header that a plugin has sent. The current name has priority
func getPluginHeader(header http.Header, name string) string {
	if value := header.Get(headerPrefix + name); value != "" {
		return value
	}
	return header.Get(legacyHeaderPrefix + name)
}

// encodeConfigureSpec encodes the start configuration of a plugin, with the current and the legacy field names
func encodeConfigureSpec(spec connectorPlugin.ConfigureSpec) ([]byte, error) {
	type runtimeConst struct {
		connectorPlugin.RuntimeConstantValue
		LegacyVersion string `json:"zoraxy_version"`
		LegacyUUID    string `json:"zoraxy_uuid"`
	}
	return json.Marshal(struct {
		connectorPlugin.ConfigureSpec
		RuntimeConst runtimeConst `json:"runtime_const"` //Replaces the field of ConfigureSpec
		LegacyPort   int          `json:"zoraxy_port,omitempty"`
	}{
		ConfigureSpec: spec,
		RuntimeConst: runtimeConst{
			RuntimeConstantValue: spec.RuntimeConst,
			LegacyVersion:        spec.RuntimeConst.ConnectorVersion,
			LegacyUUID:           spec.RuntimeConst.ConnectorUUID,
		},
		LegacyPort: spec.ConnectorPort,
	})
}
