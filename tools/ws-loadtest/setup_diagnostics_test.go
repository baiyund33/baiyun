package main

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSetupFailureClassificationAndRedaction(t *testing.T) {
	for _, tc := range []struct {
		name            string
		err             error
		status          int
		category, phase string
	}{
		{"http", httpFailure{403}, 0, "http", "http_upgrade"},
		{"bad200", errors.New("private-token"), 200, "http", "http_upgrade"},
		{"timeout", context.DeadlineExceeded, 0, "timeout", "http_upgrade"},
		{"cancel", context.Canceled, 0, "cancelled", "http_upgrade"},
		{"dns", &net.DNSError{Err: "private-token", Name: "secret-host"}, 0, "dns", "dns"},
		{"tcp", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}, 0, "tcp", "tcp_connect"},
		{"tls", x509.UnknownAuthorityError{}, 0, "tls", "tls"},
		{"eof", io.ErrUnexpectedEOF, 0, "eof", "http_upgrade"},
		{"protocol", nil, 101, "protocol", "http_upgrade"},
		{"unknown", errors.New("password=Secret JWT private-token"), 0, "unknown", "http_upgrade"},
		{"wrapped", &setupRequestError{phase: "tls", message: "safe", cause: &url.Error{Op: "POST", URL: "https://password:Secret@host/?token=private-token", Err: context.DeadlineExceeded}}, 0, "timeout", "tls"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var report loadReport
			recordSetupFailure(&report, "handshake", 0, 17, time.Millisecond, tc.err, tc.status, "http_upgrade")
			f := report.SetupFailures[0]
			if f.Category != tc.category || f.Phase != tc.phase || f.AccountIndex != 1 {
				t.Fatalf("%+v", f)
			}
			data, _ := json.Marshal(report)
			for _, secret := range []string{"private-token", "Secret", "secret-host", "password="} {
				if strings.Contains(string(data), secret) {
					t.Fatalf("sensitive diagnostics: %s", data)
				}
			}
		})
	}
	var report loadReport
	for i := 0; i < 73; i++ {
		recordSetupFailure(&report, "login", i, 0, 0, httpFailure{401}, 0, "http_response")
	}
	if len(report.SetupFailures) != 50 || report.SetupFailuresOmitted != 23 || report.SetupFailureCounts["login/http_response/http/HTTP_401"] != 73 {
		t.Fatalf("bad cap: %+v", report)
	}
}

func TestOnlineSetupDiagnosticsHTTPAndBody(t *testing.T) {
	for _, kind := range []string{"login_http", "login_body", "login_identity", "handshake_http", "handshake_timeout"} {
		t.Run(kind, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				if r.URL.Path == "/api/user/login" {
					switch kind {
					case "login_http":
						w.WriteHeader(429)
						fmt.Fprint(w, "private-token")
						return
					case "login_body":
						fmt.Fprint(w, "invalid-private-token")
						return
					case "login_identity":
						fmt.Fprint(w, `{"id":0,"accessToken":"private-token"}`)
						return
					}
					fmt.Fprintf(w, `{"id":17,"accessToken":"private-token","accessExpire":%d}`, time.Now().Add(time.Hour).Unix())
					return
				}
				if kind == "handshake_timeout" {
					select {
					case <-r.Context().Done():
					case <-time.After(300 * time.Millisecond):
					}
					return
				}
				w.Header().Set("Sec-WebSocket-Protocol", "private-token")
				w.WriteHeader(503)
				fmt.Fprint(w, "password=Secret")
			}))
			defer server.Close()
			o := options{users: 1, userAPI: server.URL, wsURL: "ws" + strings.TrimPrefix(server.URL, "http") + "/ws", origin: server.URL, timeout: 100 * time.Millisecond, duration: time.Millisecond, loginConcurrency: 1, connectConcurrency: 1}
			api := newAPI(o.timeout)
			defer api.client.CloseIdleConnections()
			api.credentials = map[string]string{passwordEnvironment: "Secret"}
			report, err := runConnections(context.Background(), o, api, parallelEntries(1), "diagnostics")
			if err == nil || report.Status != "failed" || len(report.SetupFailures) != 1 {
				t.Fatalf("%+v %v", report, err)
			}
			f := report.SetupFailures[0]
			expected := map[string]string{"login_http": "http", "login_body": "response", "login_identity": "identity", "handshake_http": "http", "handshake_timeout": "timeout"}[kind]
			if f.Category != expected {
				t.Fatalf("%s: %+v", kind, f)
			}
			if kind == "handshake_http" && f.HTTPStatus != 503 || kind == "login_http" && f.HTTPStatus != 429 {
				t.Fatalf("missing status: %+v", f)
			}
			if report.SetupDiagnosticsVersion != 1 || report.CancelledLogins+report.CancelledConnectionAttempts != 0 {
				t.Fatal("bad metadata")
			}
			data, _ := json.Marshal(report)
			if strings.Contains(string(data), "private-token") || strings.Contains(string(data), "Secret") {
				t.Fatalf("secret persisted: %s", data)
			}
		})
	}
}

func TestLoginTransportCauseSafeAndClassified(t *testing.T) {
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Secret"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := api.login(ctx, "http://127.0.0.1:1", account{Phone: "private-account"})
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("bad wrapping: %v", err)
	}
}

func TestHandshakeSampleKeepsManifestIndexAfterLoginFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/user/login" {
			var body struct{ Phone string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Phone == "parallel0001" {
				w.WriteHeader(401)
				return
			}
			fmt.Fprintf(w, `{"id":17,"accessToken":"private-token","accessExpire":%d}`, time.Now().Add(time.Hour).Unix())
			return
		}
		w.WriteHeader(503)
	}))
	defer server.Close()
	o := options{users: 2, userAPI: server.URL, wsURL: "ws" + strings.TrimPrefix(server.URL, "http") + "/ws", origin: server.URL, timeout: time.Second, duration: time.Millisecond, loginConcurrency: 2, connectConcurrency: 2}
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	api.credentials = map[string]string{passwordEnvironment: "Secret"}
	report, _ := runConnections(context.Background(), o, api, parallelEntries(2), "index")
	if len(report.SetupFailures) != 2 || report.SetupFailures[0].AccountIndex != 1 || report.SetupFailures[1].AccountIndex != 2 {
		t.Fatalf("bad manifest index: %+v", report.SetupFailures)
	}
}
