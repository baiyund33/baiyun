package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func idleFixture(t *testing.T, failures bool) (string, *atomic.Int64, *atomic.Int64) {
	t.Helper()
	var attempts, pongs, messages atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt := attempts.Add(1)
		if failures && attempt == 1 {
			w.WriteHeader(503)
			return
		}
		upgrader := websocket.Upgrader{Subprotocols: []string{"baiyun"}, CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		conn.SetPongHandler(func(string) error { pongs.Add(1); return conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond)) })
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				_, _, err := conn.ReadMessage()
				if err != nil {
					return
				}
				messages.Add(1)
			}
		}()
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		drop := time.NewTimer(60 * time.Millisecond)
		defer drop.Stop()
		for {
			select {
			case <-done:
				return
			case <-drop.C:
				if failures && attempt == 2 {
					return
				}
			case <-ticker.C:
				if conn.WriteControl(websocket.PingMessage, []byte("heartbeat"), time.Now().Add(100*time.Millisecond)) != nil {
					return
				}
			}
		}
	}))
	t.Cleanup(server.Close)
	return "ws" + strings.TrimPrefix(server.URL, "http"), &pongs, &messages
}

func idleOptions(t *testing.T, api *apiClient, mock *mockService) (options, []account) {
	t.Helper()
	o := options{connectionsOnly: true, users: 3, phonePrefix: "idle", accounts: filepath.Join(t.TempDir(), "accounts.local.json"),
		userAPI: mock.server.URL, socialAPI: mock.server.URL, origin: "http://localhost:3000", timeout: time.Second, duration: 650 * time.Millisecond}
	if err := prepare(context.Background(), o, api); err != nil {
		t.Fatal(err)
	}
	manifest, err := readAccountsWithLookup(o.accounts, o.users, api.environment)
	if err != nil {
		t.Fatal(err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if len(mock.friends) != 0 || len(mock.applications) != 0 {
		t.Fatal("online test prepared friend relationships")
	}
	return o, manifest.Accounts
}

func TestOnlineConnectionsMaintainHeartbeatsWithoutBusinessTraffic(t *testing.T) {
	mock := newMock(t)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o, entries := idleOptions(t, api, mock)
	ws, pongs, messages := idleFixture(t, false)
	o.wsURL = ws
	report, err := runLoad(context.Background(), o, api, entries, "idle-run")
	if err != nil || report.Status != "passed" {
		t.Fatalf("status=%s err=%v", report.Status, err)
	}
	if report.ConnectionAttempts != 3 || report.Connected != 3 || report.PeakConnections != 3 || report.OnlineAtEnd != 3 || report.ActiveConnections != 0 {
		t.Fatalf("wrong connection counts: %+v", report)
	}
	if report.Disconnects != 0 || report.ConnectionFailures != 0 || report.Written != 0 || messages.Load() != 0 {
		t.Fatal("normal closing counted as failure or business messages sent")
	}
	if pongs.Load() < 3 || report.HandshakeLatency.Samples != 3 || report.HoldSeconds < o.duration.Seconds() {
		t.Fatal("heartbeat, timing or samples missing")
	}
}

func TestOnlineConnectionsRecordPartialHandshakeFailureAndDisconnect(t *testing.T) {
	mock := newMock(t)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o, entries := idleOptions(t, api, mock)
	ws, _, messages := idleFixture(t, true)
	o.wsURL = ws
	report, err := runLoad(context.Background(), o, api, entries, "idle-fail")
	if err == nil || report.Status != "failed" || report.ConnectionAttempts != 3 || report.Connected != 2 || report.ConnectionFailures != 1 || report.Disconnects != 1 || report.OnlineAtEnd != 1 || report.ActiveConnections != 0 {
		t.Fatalf("failure counts: %+v err=%v", report, err)
	}
	if messages.Load() != 0 {
		t.Fatal("unexpected business send")
	}
	if len(report.DisconnectDetails) != 1 || report.DisconnectDetails[0].UserID <= 0 || report.DisconnectDetails[0].Category == "" {
		t.Fatalf("missing abrupt-close diagnostics: %+v", report.DisconnectDetails)
	}
}

func TestOnlineConnectionsRecordServerCloseCode(t *testing.T) {
	mock := newMock(t)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o, entries := idleOptions(t, api, mock)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{Subprotocols: []string{"baiyun"}, CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1001, "连接超时"), time.Now().Add(time.Second))
		_, _, _ = conn.ReadMessage()
	}))
	defer server.Close()
	o.wsURL = "ws" + strings.TrimPrefix(server.URL, "http")
	report, err := runLoad(context.Background(), o, api, entries, "server-close")
	if err == nil || report.Disconnects != 3 || len(report.DisconnectDetails) != 3 {
		t.Fatalf("missing close diagnostics: %+v %v", report, err)
	}
	for _, detail := range report.DisconnectDetails {
		if detail.CloseCode != 1001 || detail.Error != "对端关闭原因为：连接超时" {
			t.Fatalf("wrong close detail: %+v", detail)
		}
	}
}

func TestOnlineConnectionsCancelClosesSockets(t *testing.T) {
	mock := newMock(t)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o, entries := idleOptions(t, api, mock)
	ws, _, messages := idleFixture(t, false)
	o.wsURL, o.duration = ws, time.Second*5
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(150*time.Millisecond, cancel)
	defer timer.Stop()
	report, err := runLoad(ctx, o, api, entries, "idle-stop")
	if err == nil || report.Status != "interrupted" || report.ActiveConnections != 0 || report.Disconnects != 0 || messages.Load() != 0 {
		t.Fatalf("stop failed: %+v %v", report, err)
	}
	if len(report.DisconnectDetails) != 0 {
		t.Fatal("cancel cleanup recorded as abnormal")
	}
}

func TestOnlineDashboardAllowsOddUsersAndSkipsMessageBudget(t *testing.T) {
	request := validDashboardRequest("https://example.test")
	request.ConnectionsOnly, request.Users, request.DurationSeconds, request.IntervalMs = true, 3, 600, 100
	if _, err := dashboardOptions(request); err != nil {
		t.Fatal(err)
	}
	request.Users = 10000
	if _, err := dashboardOptions(request); err != nil {
		t.Fatal("message budget applied to idle connections:", err)
	}
	request.IntervalMs, request.DrainSeconds = 0, -1
	if _, err := dashboardOptions(request); err != nil {
		t.Fatal("hidden message controls applied to idle mode:", err)
	}
	request.TargetID = 17
	if _, err := dashboardOptions(request); err == nil {
		t.Fatal("idle mode accepted hub target")
	}
}

func TestOnlineConnectionsReportLoginFailuresBeforeHandshake(t *testing.T) {
	mock := newMock(t)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o, entries := idleOptions(t, api, mock)
	api.credentials[passwordEnvironment] = "Wrong-password"
	o.wsURL = "ws://127.0.0.1:1/ws"
	report, err := runLoad(context.Background(), o, api, entries, "idle-login-fail")
	if err == nil || report.LoginFailures != 3 || report.ConnectionAttempts != 0 || report.Connected != 0 || report.Status != "failed" {
		t.Fatalf("login failures misclassified: %+v %v", report, err)
	}
}
