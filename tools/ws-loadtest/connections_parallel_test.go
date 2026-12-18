package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func updateSetupPeak(active, peak *atomic.Int64) {
	n := active.Add(1)
	for p := peak.Load(); n > p; p = peak.Load() {
		if peak.CompareAndSwap(p, n) {
			break
		}
	}
}

func parallelEntries(count int) []account {
	entries := make([]account, count)
	for i := range entries {
		entries[i] = account{Phone: fmt.Sprintf("parallel%04d", i+1)}
	}
	return entries
}

func parallelLoginServer(t *testing.T, duplicate bool, delay time.Duration) (*httptest.Server, *atomic.Int64) {
	t.Helper()
	var active, peak atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Phone, Password string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		updateSetupPeak(&active, &peak)
		defer active.Add(-1)
		select {
		case <-r.Context().Done():
			return
		case <-time.After(delay):
		}
		var id int
		_, _ = fmt.Sscanf(body.Phone, "parallel%d", &id)
		if duplicate {
			id = 1
		}
		fmt.Fprintf(w, `{"id":%d,"accessToken":"private-token","accessExpire":%d}`, id, time.Now().Add(time.Hour).Unix())
	}))
	t.Cleanup(server.Close)
	return server, &peak
}

func TestOnlineParallelLoginHandshakeBoundsAndCleanup(t *testing.T) {
	login, loginPeak := parallelLoginServer(t, false, 15*time.Millisecond)
	var active, peak atomic.Int64
	ws := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		updateSetupPeak(&active, &peak)
		time.Sleep(25 * time.Millisecond)
		active.Add(-1)
		u := websocket.Upgrader{Subprotocols: []string{"baiyun"}, CheckOrigin: func(*http.Request) bool { return true }}
		conn, err := u.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer ws.Close()
	o := options{connectionsOnly: true, users: 12, userAPI: login.URL, wsURL: "ws" + strings.TrimPrefix(ws.URL, "http"),
		origin: login.URL, timeout: time.Second, duration: 40 * time.Millisecond, loginConcurrency: 4, connectConcurrency: 3}
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	var progressMu sync.Mutex
	last := map[string]int{}
	o.preparationProgress = func(stage string, done, total int) {
		progressMu.Lock()
		defer progressMu.Unlock()
		if done <= last[stage] || done > total {
			t.Errorf("nonmonotonic progress: %s %d", stage, done)
		}
		last[stage] = done
	}
	report, err := runConnections(context.Background(), o, api, parallelEntries(12), "parallel")
	if err != nil || report.Status != "passed" {
		t.Fatalf("%+v %v", report, err)
	}
	if loginPeak.Load() < 2 || loginPeak.Load() > 4 || peak.Load() < 2 || peak.Load() > 3 {
		t.Fatalf("limits not applied login=%d handshake=%d", loginPeak.Load(), peak.Load())
	}
	if report.PeakLoginInFlight > 4 || report.PeakLoginInFlight < 2 || report.PeakHandshakeInFlight > 3 || report.PeakHandshakeInFlight < 2 {
		t.Fatalf("bad peaks: %+v", report)
	}
	if report.LoginAttempts != 12 || report.LoginSucceeded != 12 || report.ConnectionAttempts != 12 || report.Connected != 12 || report.OnlineAtEnd != 12 || report.ActiveConnections != 0 || report.Disconnects != 0 || report.LoginSeconds <= 0 || report.ConnectionSetupSeconds <= 0 || report.HoldSeconds < o.duration.Seconds() {
		t.Fatalf("incorrect results: %+v", report)
	}
	data, _ := json.Marshal(report)
	if strings.Contains(string(data), "private-token") || strings.Contains(string(data), "Test-password") {
		t.Fatal("credentials in report")
	}
}

func TestOnlineParallelDuplicateIdentityStopsBeforeHandshake(t *testing.T) {
	login, _ := parallelLoginServer(t, true, 5*time.Millisecond)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Test-password"}
	o := options{connectionsOnly: true, users: 6, userAPI: login.URL, wsURL: "ws://127.0.0.1:1/ws", timeout: time.Second, duration: time.Second, loginConcurrency: 3, connectConcurrency: 3}
	r, err := runConnections(context.Background(), o, api, parallelEntries(6), "duplicate")
	if err == nil || r.ConnectionAttempts != 0 || r.ActiveConnections != 0 {
		t.Fatalf("duplicate accepted: %+v %v", r, err)
	}
}

func TestOnlineParallelCancelDuringLoginOrHandshake(t *testing.T) {
	for _, phase := range []string{"login", "handshake"} {
		t.Run(phase, func(t *testing.T) {
			started := make(chan struct{})
			finish := make(chan struct{})
			var once sync.Once
			block := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				once.Do(func() { close(started) })
				select {
				case <-r.Context().Done():
				case <-finish:
				}
			}))
			defer block.Close()
			defer close(finish)
			login, _ := parallelLoginServer(t, false, 0)
			o := options{connectionsOnly: true, users: 6, userAPI: login.URL, wsURL: "ws" + strings.TrimPrefix(block.URL, "http"), timeout: time.Second, duration: time.Second, loginConcurrency: 3, connectConcurrency: 2}
			if phase == "login" {
				o.userAPI = block.URL
			}
			api := newAPI(time.Second)
			defer api.client.CloseIdleConnections()
			api.credentials = map[string]string{passwordEnvironment: "Test-password"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan loadReport, 1)
			go func() { r, _ := runConnections(ctx, o, api, parallelEntries(6), "cancel"); done <- r }()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("setup did not start")
			}
			cancel()
			select {
			case r := <-done:
				if r.Status != "interrupted" || r.ActiveConnections != 0 || r.Disconnects != 0 || r.LoginFailures != 0 || r.ConnectionFailures != 0 {
					t.Fatalf("bad cancel: %+v", r)
				}
				if phase == "login" && (r.CancelledLogins == 0 || r.ConnectionAttempts != 0) {
					t.Fatalf("login cancellation not recorded: %+v", r)
				}
				if phase == "handshake" && r.CancelledConnectionAttempts == 0 {
					t.Fatalf("handshake cancellation not recorded: %+v", r)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("cancellation hung")
			}
		})
	}
}

func TestSetupWorkerGlobalRampBoundsAndFatalError(t *testing.T) {
	var active, peak atomic.Int64
	start := time.Now()
	err := runSetupWorkers(context.Background(), 6, 3, 10*time.Millisecond, func(ctx context.Context, i int) error {
		updateSetupPeak(&active, &peak)
		defer active.Add(-1)
		if !waitDuration(ctx, 25*time.Millisecond) {
			return ctx.Err()
		}
		return nil
	})
	if err != nil || peak.Load() < 2 || peak.Load() > 3 || time.Since(start) < 50*time.Millisecond {
		t.Fatalf("ramp/worker limit lost: %v peak=%d", err, peak.Load())
	}
	var calls atomic.Int64
	sentinel := errors.New("stop")
	err = runSetupWorkers(context.Background(), 100, 1, 0, func(context.Context, int) error { calls.Add(1); return sentinel })
	if !errors.Is(err, sentinel) || calls.Load() != 1 {
		t.Fatalf("fatal did not stop dispatch: %d %v", calls.Load(), err)
	}
}

func TestOnlineConcurrencyConfigAndCapabilities(t *testing.T) {
	r := validDashboardRequest("https://example.test")
	r.ConnectionsOnly = true
	o, err := dashboardOptions(r)
	if err != nil || o.loginConcurrency != 10 || o.connectConcurrency != 20 {
		t.Fatal("defaults lost", err)
	}
	r.LoginConcurrency, r.ConnectConcurrency = 3, 7
	o, err = dashboardOptions(r)
	if err != nil || o.loginConcurrency != 3 || o.connectConcurrency != 7 {
		t.Fatal("settings lost", err)
	}
	for _, pair := range [][2]int{{-1, 2}, {101, 2}, {1, 201}} {
		r.LoginConcurrency, r.ConnectConcurrency = pair[0], pair[1]
		if _, err = dashboardOptions(r); err == nil {
			t.Fatal("unsafe concurrency accepted")
		}
	}
	if _, err := parseOptions([]string{"-connections-only", "-login-concurrency", "0"}, io.Discard); err == nil {
		t.Fatal("CLI accepted zero")
	}
	d, _ := newDashboard()
	w := controlRequest(d, "GET", "status", nil, d.key)
	var state dashboardState
	if json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.SetupConcurrencySupported {
		t.Fatal("missing capability")
	}
}
