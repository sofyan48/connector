package mcpserver

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sofyan48/connector/mod/apitoken"
	"github.com/sofyan48/connector/mod/database"
	"github.com/sofyan48/connector/mod/database/dbinc"
	"github.com/sofyan48/connector/mod/info/logger"
)

func newTestServer(t *testing.T) (*Server, func() *Server) {
	t.Helper()
	db, err := database.NewDatabase(filepath.Join(t.TempDir(), "test.db"), dbinc.BackendBoltDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	log, err := logger.NewFmtLogger()
	if err != nil {
		t.Fatal(err)
	}
	open := func() *Server {
		return New(Options{Database: db, Logger: log, Version: "test", Register: func(server *mcp.Server) {
			mcp.AddTool(server, &mcp.Tool{Name: "hello"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, map[string]string, error) {
				return nil, map[string]string{"hello": "world"}, nil
			})
		}})
	}
	return open(), open
}

func request(s *Server, path string, header map[string]string) int {
	r := httptest.NewRequest(http.MethodPost, "https://mcp.example.com"+path,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range header {
		r.Header.Set(key, value)
	}
	w := httptest.NewRecorder()
	s.handler.ServeHTTP(w, r)
	return w.Code
}

func TestAccess(t *testing.T) {
	s, reopen := newTestServer(t)
	secret, err := s.CreateToken(" test ", 30)
	if err != nil {
		t.Fatal(err)
	}
	info := s.Tokens()[0]
	if info.Name != "test" || info.LastUsed != 0 || strings.Contains(info.ID, secret) {
		t.Errorf("unexpected token %+v", info)
	}
	bearer := "Bearer " + secret

	for _, test := range []struct {
		name   string
		path   string
		header map[string]string
		want   int
	}{
		{"no token", EndpointPath, nil, 401},
		{"wrong token", EndpointPath, map[string]string{"Authorization": bearer + "x"}, 401},
		{"stored hash", EndpointPath, map[string]string{"Authorization": "Bearer " + apitoken.Hash(secret)}, 401},
		{"basic auth", EndpointPath, map[string]string{"Authorization": "Basic " + secret}, 401},
		{"valid", EndpointPath, map[string]string{"Authorization": bearer}, 200},
		{"claude origin", EndpointPath, map[string]string{"Authorization": bearer, "Origin": "https://claude.ai"}, 200},
		{"own origin", EndpointPath, map[string]string{"Authorization": bearer, "Origin": "https://mcp.example.com"}, 200},
		{"other origin", EndpointPath, map[string]string{"Authorization": bearer, "Origin": "https://evil.example"}, 403},
		{"null origin", EndpointPath, map[string]string{"Authorization": bearer, "Origin": "null"}, 403},
		{"admin API", "/api/proxy/list", map[string]string{"Authorization": bearer}, 404},
	} {
		if got := request(s, test.path, test.header); got != test.want {
			t.Errorf("%s: got %d, want %d", test.name, got, test.want)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := httptest.NewRecorder()
		s.handler.ServeHTTP(w, httptest.NewRequest(method, "/", nil))
		if w.Code != 200 {
			t.Errorf("health check with %s: got %d", method, w.Code)
		}
	}
	if s.Tokens()[0].LastUsed == 0 {
		t.Error("last use not recorded")
	}

	s = reopen() //Tokens are kept
	if got := request(s, EndpointPath, map[string]string{"Authorization": bearer}); got != 200 {
		t.Errorf("after restart: got %d", got)
	}
	if err := s.RevokeToken(info.ID); err != nil {
		t.Fatal(err)
	}
	for _, server := range []*Server{s, reopen()} {
		if got := request(server, EndpointPath, map[string]string{"Authorization": bearer}); got != 401 {
			t.Errorf("revoked token: got %d", got)
		}
	}
}

func TestExpiryAndRateLimit(t *testing.T) {
	s, _ := newTestServer(t)
	now := time.Now()
	s.tokens.Now = func() time.Time { return now }
	secret, err := s.CreateToken("test", 1)
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]string{"Authorization": "Bearer " + secret}
	for i := 0; i < requestBurst; i++ {
		if got := request(s, EndpointPath, header); got != 200 {
			t.Fatalf("request %d: got %d", i, got)
		}
	}
	if got := request(s, EndpointPath, header); got != 429 {
		t.Errorf("above the limit: got %d", got)
	}
	now = now.Add(23 * time.Hour)
	if got := request(s, EndpointPath, header); got != 200 {
		t.Errorf("before expiry: got %d", got)
	}
	now = now.Add(time.Hour)
	if got := request(s, EndpointPath, header); got != 401 || !s.Tokens()[0].Expired {
		t.Errorf("expired: got %d", got)
	}
}

func TestCreateLimits(t *testing.T) {
	s, _ := newTestServer(t)
	for _, name := range []string{"", "  ", "a\nb", strings.Repeat("a", 65)} {
		if _, err := s.CreateToken(name, 1); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	if _, err := s.CreateToken("a", -1); err == nil {
		t.Error("negative lifetime accepted")
	}
	for i := 0; i < 20; i++ {
		if _, err := s.CreateToken("a", 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateToken("a", 0); err == nil {
		t.Error("too many tokens accepted")
	}
}

type bearerTransport string

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func TestListenerAndClient(t *testing.T) {
	s, _ := newTestServer(t)
	defer s.Close()
	s.Start()
	if running, _ := s.Status(); running {
		t.Fatal("running by default")
	}

	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := occupied.Addr().(*net.TCPAddr).Port
	if err := s.SetSettings(Settings{Enabled: true, Port: port}); err == nil || s.Settings().Enabled {
		t.Error("occupied port accepted")
	}
	occupied.Close()
	if err := s.SetSettings(Settings{Enabled: true, Port: port}); err != nil {
		t.Fatal(err)
	}

	secret, _ := s.CreateToken("test", 0)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   "http://" + address(port) + EndpointPath,
		HTTPClient: &http.Client{Transport: bearerTransport(secret)},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "hello"})
	if err != nil || result.IsError {
		t.Fatalf("call failed: %v %+v", err, result)
	}
	session.Close()

	if err := s.SetSettings(Settings{Port: port}); err != nil {
		t.Fatal(err)
	}
	if _, err := net.Dial("tcp", address(port)); err == nil {
		t.Error("still listening after it was disabled")
	}
}
