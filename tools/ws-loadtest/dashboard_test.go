package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func validDashboardRequest(server string) dashboardRequest {
	return dashboardRequest{dashboardSettings: dashboardSettings{Server: server, Mode: "all", Users: 2, Prefix: "webtest",
		DurationSeconds: 1, IntervalMs: 100, RampMs: 0, TimeoutMs: 500, DrainSeconds: 1}, Password: "Test-password", ConfirmData: true}
}

func controlRequest(d *dashboard, method, path string, body any, key string) *httptest.ResponseRecorder {
	var data bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&data).Encode(body)
	}
	r := httptest.NewRequest(method, "http://127.0.0.1:19090/ws-loadtest-control/"+path, &data)
	r.Header.Set("Origin", "http://localhost:3000")
	r.Header.Set("X-Loadtest-Key", key)
	w := httptest.NewRecorder()
	d.ServeHTTP(w, r)
	return w
}

func TestDashboardRejectsUnsafeParameters(t *testing.T) {
	base := validDashboardRequest("https://example.test")
	if _, err := dashboardOptions(base); err != nil {
		t.Fatal(err)
	}
	cases := []dashboardRequest{base, base, base, base, base, base, base, base}
	cases[0].ConfirmData = false
	cases[1].Mode = "dashboard"
	cases[2].Prefix = "../escape"
	cases[3].Server = "https://user:password@example.test"
	cases[4].Users = 3
	cases[5].IntervalMs = 0
	cases[6].Password = ""
	cases[7].TargetID = 17
	for i, request := range cases {
		if _, err := dashboardOptions(request); err == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
	base.Users, base.DurationSeconds, base.IntervalMs = 10000, 30, 1000
	if _, err := dashboardOptions(base); err != nil {
		t.Fatal("valid 10000-user parameters rejected:", err)
	}
	base.DurationSeconds, base.IntervalMs = 600, 100
	if _, err := dashboardOptions(base); err == nil {
		t.Fatal("unbounded message plan accepted")
	}
}

func TestDashboardLocalOriginAndNonce(t *testing.T) {
	d, err := newDashboard()
	if err != nil {
		t.Fatal(err)
	}
	if got := controlRequest(d, "GET", "status", nil, "").Code; got != 403 {
		t.Fatalf("missing key: %d", got)
	}
	if got := controlRequest(d, "GET", "session", nil, ""); got.Code != 200 || !strings.Contains(got.Body.String(), d.key) {
		t.Fatal("session failed")
	}
	r := httptest.NewRequest("GET", "http://evil.test:19090/ws-loadtest-control/session", nil)
	w := httptest.NewRecorder()
	d.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("non-local host accepted")
	}
	r = httptest.NewRequest("GET", "http://127.0.0.1:19090/ws-loadtest-control/session", nil)
	r.Header.Set("Origin", "https://evil.test")
	w = httptest.NewRecorder()
	d.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("external origin accepted")
	}
	if got := controlRequest(d, "POST", "stop", map[string]string{"runId": "old"}, d.key).Code; got != 409 {
		t.Fatal("stale stop accepted")
	}
}

func TestDashboardRunsRealEngineAgainstMockAndOmitsSecrets(t *testing.T) {
	t.Chdir(t.TempDir())
	mock := newMock(t)
	mock.allowedOrigin = mock.server.URL
	d, err := newDashboard()
	if err != nil {
		t.Fatal(err)
	}
	request := validDashboardRequest(mock.server.URL)
	start := controlRequest(d, "POST", "start", request, d.key)
	if start.Code != 202 {
		t.Fatalf("start=%d %s", start.Code, start.Body.String())
	}
	if got := controlRequest(d, "POST", "start", request, d.key).Code; got != 409 {
		t.Fatalf("overlapping run accepted: %d", got)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		d.mu.Lock()
		running := d.state.Running
		d.mu.Unlock()
		if !running {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.mu.Lock()
	state := d.state
	d.mu.Unlock()
	if state.Running || state.Error != "" || state.Report == nil || state.Report.Status != "passed" {
		t.Fatalf("unexpected final state: %+v", state)
	}
	if state.Report.Written == 0 || state.Report.Written != state.Report.Received || state.Report.Written != state.Report.Acknowledged {
		t.Fatal("send/ack/receive mismatch")
	}
	status := controlRequest(d, "GET", "status", nil, d.key)
	for _, secret := range []string{"Test-password", "targetPassword", "accessToken", "targetPhone"} {
		if strings.Contains(status.Body.String(), secret) {
			t.Fatalf("secret in status: %s", secret)
		}
	}
	d.wg.Wait()
}

func TestDashboardStopCancelsCurrentJobOnly(t *testing.T) {
	d, _ := newDashboard()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d.state, d.cancel = dashboardState{Running: true, RunID: "current", Stage: "running"}, cancel
	if got := controlRequest(d, http.MethodPost, "stop", map[string]string{"runId": "old"}, d.key).Code; got != 409 || ctx.Err() != nil {
		t.Fatal("old stop changed active job")
	}
	if got := controlRequest(d, http.MethodPost, "stop", map[string]string{"runId": "current"}, d.key).Code; got != 200 || ctx.Err() == nil {
		t.Fatal("active stop did not cancel")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state.Stage != "stopping" {
		t.Fatal("missing stopping stage")
	}
}
