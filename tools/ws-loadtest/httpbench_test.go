package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func validHTTPBench(server string) httpBenchRequest {
	return httpBenchRequest{httpBenchSettings: httpBenchSettings{Server: server, Path: "/api/social/friends?page=1&pageSize=20", Levels: []int{1, 5}, DurationSeconds: 1, MaxRequests: 6, TimeoutMs: 500}, Phone: "test", Password: "test-password"}
}

func TestHTTPBenchValidationAndDirectTransport(t *testing.T) {
	r := validHTTPBench("https://example.test")
	if err := validateHTTPBench(r); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"https://other.test/api/social/friends", "/api/user/delete", "/api/social/friends?page=2&pageSize=20"} {
		r.Path = path
		if validateHTTPBench(r) == nil {
			t.Fatal("accepted nonallowlisted path")
		}
	}
	r = validHTTPBench("https://user:password@example.test")
	if validateHTTPBench(r) == nil {
		t.Fatal("accepted URL credentials")
	}
	r = validHTTPBench("https://example.test")
	r.Levels = []int{10, 5}
	if validateHTTPBench(r) == nil {
		t.Fatal("accepted descending stages")
	}
	client := benchHTTPClient(50)
	defer client.CloseIdleConnections()
	transport := client.Transport.(*http.Transport)
	if transport.Proxy != nil || transport.MaxConnsPerHost != 50 || transport.MaxIdleConnsPerHost != 50 || !transport.ForceAttemptHTTP2 {
		t.Fatal("transport kept proxy or low pool limit")
	}
}

func TestHTTPBenchBudgetParallelismTraceAndAuth(t *testing.T) {
	var active, peak atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer secret-token" {
			t.Error("missing GET or auth")
		}
		n := active.Add(1)
		defer active.Add(-1)
		for p := peak.Load(); n > p; p = peak.Load() {
			if peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"list":[]}`))
	}))
	defer server.Close()
	r := validHTTPBench(server.URL)
	r.MaxRequests = 12
	report := runHTTPStage(context.Background(), r.httpBenchSettings, 4, "secret-token", nil)
	if report.Attempted != 12 || report.Completed != 12 || report.Succeeded != 12 || report.Cancelled != 0 || peak.Load() > 4 || peak.Load() < 2 {
		t.Fatalf("bad counts/parallelism: %+v peak=%d", report, peak.Load())
	}
	if report.Latency.Samples != 12 || report.FirstByte.Samples != 12 || report.ConnectionWait.Samples != 12 || report.Protocols["HTTP/1.1"] != 12 || report.ReusedConnections == 0 {
		t.Fatalf("missing trace: %+v", report)
	}
	data, _ := json.Marshal(report)
	if strings.Contains(string(data), "secret-token") {
		t.Fatal("report leaked token")
	}
}

func TestHTTPBenchFailureTimeoutAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		handler       http.HandlerFunc
		reason, state string
	}{
		{"html", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("<html>SPA</html>")) }, "响应不是有效JSON", "completed"},
		{"redirect", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "http://127.0.0.1:1/secret")
			w.WriteHeader(302)
		}, "HTTP 302", "completed"},
		{"401", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, "HTTP 401", "unauthorized"},
		{"timeout", func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }, "请求超时", "completed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(tc.handler)
			defer server.Close()
			r := validHTTPBench(server.URL)
			r.MaxRequests = 1
			r.TimeoutMs = 30
			s := runHTTPStage(context.Background(), r.httpBenchSettings, 1, "token", nil)
			if s.Succeeded != 0 || s.Completed != 1 || s.Errors[tc.reason] != 1 || s.State != tc.state {
				t.Fatalf("misclassified: %+v", s)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	r := validHTTPBench(server.URL)
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(40*time.Millisecond, cancel)
	defer timer.Stop()
	defer cancel()
	s := runHTTPStage(ctx, r.httpBenchSettings, 3, "token", nil)
	if s.State != "stopped" || s.Cancelled != 3 || s.Completed != 0 || s.InFlight != 0 {
		t.Fatalf("cancel counted as error: %+v", s)
	}
}

func TestHTTPDashboardTwoStagesPrivacyAndMutualExclusion(t *testing.T) {
	var logins, queries atomic.Int64
	gate := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/user/login" {
			logins.Add(1)
			_, _ = io.WriteString(w, `{"id":17,"accessToken":"private-token","accessExpire":2000000000}`)
			return
		}
		queries.Add(1)
		<-gate
		if r.Header.Get("X-Loadtest-Run") == "" || r.Header.Get("X-Loadtest-Concurrency") == "" {
			t.Error("missing log correlation headers")
		}
		_, _ = io.WriteString(w, `{"list":[]}`)
	}))
	defer server.Close()
	defer release()
	d, err := newDashboard()
	if err != nil {
		t.Fatal(err)
	}
	request := validHTTPBench(server.URL)
	data, _ := json.Marshal(request)
	call := func(method, path string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:19090/ws-loadtest-control/"+path, bytes.NewReader(body))
		r.Header.Set("X-Loadtest-Key", d.key)
		w := httptest.NewRecorder()
		d.ServeHTTP(w, r)
		return w
	}
	w := call("POST", "http/start", data)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = call("POST", "http/start", data)
	if w.Code != 409 {
		t.Fatal("concurrent HTTP job not rejected")
	}
	ws := validDashboardRequest(server.URL)
	wsData, _ := json.Marshal(ws)
	w = call("POST", "start", wsData)
	if w.Code != 409 {
		t.Fatal("WS/HTTP overlap not rejected", w.Code, w.Body.String())
	}
	release()
	d.wg.Wait()
	w = call("GET", "http/status", nil)
	var state httpBenchState
	if json.Unmarshal(w.Body.Bytes(), &state) != nil {
		t.Fatal("invalid report")
	}
	if state.Stage != "completed" || len(state.Results) != 2 || logins.Load() != 1 || queries.Load() != 12 {
		t.Fatalf("wrong staged execution: %+v logins=%d queries=%d", state, logins.Load(), queries.Load())
	}
	if strings.Contains(w.Body.String(), "private-token") || strings.Contains(w.Body.String(), "test-password") || strings.Contains(w.Body.String(), `"phone"`) {
		t.Fatal("credentials leaked")
	}
	w = call("POST", "http/stop", []byte(`{"runId":"stale"}`))
	if w.Code != 409 {
		t.Fatal("stale stop accepted")
	}
}
