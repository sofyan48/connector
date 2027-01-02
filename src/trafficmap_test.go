package main

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/sofyan48/connector/mod/dynamicproxy"
	"github.com/sofyan48/connector/mod/dynamicproxy/loadbalance"
	"github.com/sofyan48/connector/mod/statistic"
)

// The traffic flow of a host must only have that host and its own upstreams
func TestTrafficMapOfOneHost(t *testing.T) {
	oldRouter, oldCollector := dynamicProxyRouter, statisticCollector
	defer func() { dynamicProxyRouter, statisticCollector = oldRouter, oldCollector }()

	dynamicProxyRouter = &dynamicproxy.Router{ProxyEndpoints: &dynamicproxy.EndpointTable{}}
	dynamicProxyRouter.ProxyEndpoints.Store("a.test", &dynamicproxy.ProxyEndpoint{
		RootOrMatchingDomain: "A.test",
		ActiveOrigins:        []*loadbalance.Upstream{{OriginIpOrDomain: "10.0.0.1:80"}},
		InactiveOrigins:      []*loadbalance.Upstream{{OriginIpOrDomain: "10.0.0.2:80"}},
	})
	dynamicProxyRouter.ProxyEndpoints.Store("b.test", &dynamicproxy.ProxyEndpoint{
		RootOrMatchingDomain: "b.test",
		ActiveOrigins:        []*loadbalance.Upstream{{OriginIpOrDomain: "10.0.0.3:80"}},
	})
	summary := statistic.NewDailySummary()
	summary.ProxyRules.Store("A.test", 7)
	summary.ProxyRules.Store("b.test", 9)
	summary.UpstreamHostnames.Store("10.0.0.1:80", 5)
	statisticCollector = &statistic.Collector{DailySummary: summary}

	get := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		HandleTrafficMapData(w, httptest.NewRequest("GET", "/api/stats/trafficmap"+query, nil))
		return w
	}

	var got TrafficMapProxy
	if err := json.Unmarshal(get("?host=A.test").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Domain != "A.test" || got.RequestCount != 7 || len(got.Upstreams) != 2 {
		t.Fatalf("unexpected traffic map: %+v", got)
	}
	if u := got.Upstreams[0]; u.Origin != "10.0.0.1:80" || u.RequestCount != 5 || u.Inactive {
		t.Errorf("unexpected active upstream: %+v", u)
	}
	if u := got.Upstreams[1]; u.Origin != "10.0.0.2:80" || !u.Inactive {
		t.Errorf("unexpected inactive upstream: %+v", u)
	}

	for _, query := range []string{"", "?host=missing.test"} {
		var failed struct{ Error string }
		if err := json.Unmarshal(get(query).Body.Bytes(), &failed); err != nil || failed.Error == "" {
			t.Errorf("query %q: expected an error, got %v %+v", query, err, failed)
		}
	}
}
