package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func multiHTTPBench(server string) httpBenchRequest {
	r := validHTTPBench(server)
	r.Phone = ""
	r.AccountMode = "multi"
	r.Accounts = []string{"account-a", "account-b", "account-c"}
	return r
}

func TestHTTPMultiValidation(t *testing.T) {
	r := multiHTTPBench("https://example.test")
	if err := validateHTTPBench(r); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*httpBenchRequest){
		func(r *httpBenchRequest) { r.Accounts = []string{"a"} },
		func(r *httpBenchRequest) { r.Accounts = []string{"a", "a"} },
		func(r *httpBenchRequest) { r.Accounts = []string{"a", " b"} },
		func(r *httpBenchRequest) { r.Phone = "ambiguous" },
		func(r *httpBenchRequest) { r.AccountMode = "invalid" },
		func(r *httpBenchRequest) { r.Path = "/api/im/messages/17?limit=20" },
		func(r *httpBenchRequest) { r.Password = strings.Repeat("x", 73) },
	} {
		bad := multiHTTPBench("https://example.test")
		mutate(&bad)
		if validateHTTPBench(bad) == nil {
			t.Fatal("invalid account selection accepted")
		}
	}
	r = validHTTPBench("https://example.test")
	r.Accounts = []string{"a", "b"}
	if validateHTTPBench(r) == nil {
		t.Fatal("single mode accepted extra accounts")
	}
}

func TestHTTPMultiDashboardUsesEveryIdentityAndRedactsReports(t *testing.T) {
	t.Chdir(t.TempDir())
	var mu sync.Mutex
	loginCalls := map[string]int{}
	queries := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/user/login" {
			var body struct{ Phone, Password string }
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Password != "test-password" {
				t.Error("invalid login body")
			}
			mu.Lock()
			loginCalls[body.Phone]++
			mu.Unlock()
			id := map[string]int{"account-a": 1, "account-b": 2, "account-c": 3}[body.Phone]
			fmt.Fprintf(w, `{"id":%d,"accessToken":"private-%s","accessExpire":%d}`, id, body.Phone, time.Now().Add(time.Hour).Unix())
			return
		}
		mu.Lock()
		queries[r.Header.Get("Authorization")]++
		mu.Unlock()
		io.WriteString(w, `{"list":[]}`)
	}))
	defer server.Close()
	d, err := newDashboard()
	if err != nil {
		t.Fatal(err)
	}
	r := multiHTTPBench(server.URL)
	r.AccountCount = 999 // 服务端须按实际清单重算，不能信任浏览器统计。
	data, _ := json.Marshal(r)
	request := httptest.NewRequest("POST", "http://127.0.0.1:19090/ws-loadtest-control/http/start", bytes.NewReader(data))
	request.Header.Set("X-Loadtest-Key", d.key)
	w := httptest.NewRecorder()
	d.ServeHTTP(w, request)
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	d.wg.Wait()
	request = httptest.NewRequest("GET", "http://127.0.0.1:19090/ws-loadtest-control/http/status", nil)
	request.Header.Set("X-Loadtest-Key", d.key)
	w = httptest.NewRecorder()
	d.ServeHTTP(w, request)
	var report httpBenchState
	if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Stage != "completed" || report.Settings.AccountCount != 3 || report.Login.Succeeded != 3 || len(report.Results) != 2 || len(report.AccountModes) != 2 {
		t.Fatalf("wrong aggregate: %+v", report)
	}
	for _, stage := range report.Results {
		if stage.Attempted != 6 || stage.Succeeded != 6 || stage.AccountsUsed != 3 || stage.AccountsCompleted != 3 {
			t.Fatalf("wrong coverage: %+v", stage)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, phone := range r.Accounts {
		if loginCalls[phone] != 1 || queries["Bearer private-"+phone] != 4 {
			t.Fatalf("unbalanced identities: %v %v", loginCalls, queries)
		}
		if strings.Contains(w.Body.String(), phone) {
			t.Fatal("account leaked")
		}
	}
	if strings.Contains(w.Body.String(), "private-") || strings.Contains(w.Body.String(), "test-password") || strings.Contains(w.Body.String(), `"accounts":`) {
		t.Fatal("credential leak")
	}
	// 导出的磁盘报告也只能保存脱敏元数据。
	path := "tools/ws-loadtest/results/http-" + report.RunID + ".json"
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(file), "private-") || strings.Contains(string(file), "account-a") || strings.Contains(string(file), "test-password") {
		t.Fatal("file report leaked credentials")
	}
}

func TestHTTPMultiLoginFailureDuplicateIdentityAndStop(t *testing.T) {
	for _, tc := range []string{"http-failure", "duplicate-id", "cancel"} {
		t.Run(tc, func(t *testing.T) {
			var active, peak atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				n := active.Add(1)
				defer active.Add(-1)
				for old := peak.Load(); n > old; old = peak.Load() {
					if peak.CompareAndSwap(old, n) {
						break
					}
				}
				if tc == "cancel" {
					<-r.Context().Done()
					return
				}
				time.Sleep(5 * time.Millisecond)
				if tc == "http-failure" {
					w.WriteHeader(401)
					io.WriteString(w, "sensitive raw response")
					return
				}
				fmt.Fprintf(w, `{"id":1,"accessToken":"secret","accessExpire":%d}`, time.Now().Add(time.Hour).Unix())
			}))
			defer server.Close()
			r := multiHTTPBench(server.URL)
			r.Accounts = []string{"one", "two", "three", "four", "five", "six"}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc == "cancel" {
				timer := time.AfterFunc(40*time.Millisecond, cancel)
				defer timer.Stop()
			}
			var final httpLoginProgress
			tokens, err := loginHTTPAccounts(ctx, r, func(s httpLoginProgress) { final = s })
			if err == nil || tokens != nil || peak.Load() > 4 || final.Total != 6 {
				t.Fatalf("bad failure/limit: %+v err=%v peak=%d", final, err, peak.Load())
			}
			if strings.Contains(err.Error(), "sensitive") || strings.Contains(err.Error(), "secret") {
				t.Fatal("raw login data leaked")
			}
			if tc == "http-failure" && !strings.Contains(err.Error(), "HTTP 401") {
				t.Fatal("safe status code omitted")
			}
			if tc == "cancel" && (final.Failed != 0 || final.Cancelled == 0) {
				t.Fatalf("stop marked as failure: %+v", final)
			}
		})
	}
}

func TestHTTPMultiCoverageBudgetAndUnauthorized(t *testing.T) {
	for _, unauthorized := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if unauthorized {
				w.WriteHeader(401)
				return
			}
			io.WriteString(w, `{}`)
		}))
		r := multiHTTPBench(server.URL)
		r.MaxRequests = 2 // 账号数比预算大时，不虚报覆盖所有账号。
		s := runHTTPStageTokens(context.Background(), r.httpBenchSettings, 1, []string{"one", "two", "three"}, nil)
		server.Close()
		if unauthorized {
			if s.State != "unauthorized" || s.Attempted != 1 || s.Errors["HTTP 401"] != 1 {
				t.Fatalf("401 did not stop: %+v", s)
			}
		} else if s.AccountsUsed != 2 || s.AccountsCompleted != 2 || s.Attempted != 2 {
			t.Fatalf("coverage overstated: %+v", s)
		}
	}
}
