package plugins

import (
	"encoding/json"
	"net/http"
	"testing"

	connectorPlugin "github.com/sofyan48/connector/mod/plugins/connector_plugin"
)

// Plugins built with the library of Zoraxy must still get their start configuration
func TestEncodeConfigureSpec(t *testing.T) {
	spec := connectorPlugin.ConfigureSpec{
		Port:          5000,
		APIKey:        "key",
		ConnectorPort: 8000,
		RuntimeConst:  connectorPlugin.RuntimeConstantValue{ConnectorVersion: "1.2.3", ConnectorUUID: "uuid", DevelopmentBuild: true},
	}
	js, err := encodeConfigureSpec(spec)
	if err != nil {
		t.Fatal(err)
	}

	var current connectorPlugin.ConfigureSpec
	if err := json.Unmarshal(js, &current); err != nil || current != spec {
		t.Errorf("current names: got %+v, %v", current, err)
	}

	var legacy struct {
		Port         int    `json:"port"`
		APIKey       string `json:"api_key"`
		ZoraxyPort   int    `json:"zoraxy_port"`
		RuntimeConst struct {
			ZoraxyVersion    string `json:"zoraxy_version"`
			ZoraxyUUID       string `json:"zoraxy_uuid"`
			DevelopmentBuild bool   `json:"development_build"`
		} `json:"runtime_const"`
	}
	if err := json.Unmarshal(js, &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Port != 5000 || legacy.APIKey != "key" || legacy.ZoraxyPort != 8000 || legacy.RuntimeConst.ZoraxyVersion != "1.2.3" ||
		legacy.RuntimeConst.ZoraxyUUID != "uuid" || !legacy.RuntimeConst.DevelopmentBuild {
		t.Errorf("legacy names: got %s", js)
	}
}

func TestPluginHeaders(t *testing.T) {
	header := http.Header{}
	setPluginHeader(header, "RequestID", "1")
	if header.Get("X-Connector-RequestID") != "1" || header.Get("X-Zoraxy-RequestID") != "1" {
		t.Errorf("got %v", header)
	}

	header = http.Header{}
	header.Set("X-Zoraxy-Deny-Status", "429")
	if got := getPluginHeader(header, "Deny-Status"); got != "429" {
		t.Errorf("legacy header: got %q", got)
	}
	header.Set("X-Connector-Deny-Status", "451")
	if got := getPluginHeader(header, "Deny-Status"); got != "451" {
		t.Errorf("current header: got %q", got)
	}
}
