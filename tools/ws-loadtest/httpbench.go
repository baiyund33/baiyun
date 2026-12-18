package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"sync"
	"sync/atomic"
	"time"
)

type httpBenchSettings struct {
	Server          string `json:"server"`
	Path            string `json:"path"`
	Levels          []int  `json:"levels"`
	DurationSeconds int    `json:"durationSeconds"`
	MaxRequests     int    `json:"maxRequests"`
	TimeoutMs       int    `json:"timeoutMs"`
	AccountMode     string `json:"accountMode,omitempty"`
	AccountCount    int    `json:"accountCount,omitempty"`
}
type httpBenchRequest struct {
	httpBenchSettings
	Phone    string   `json:"phone"`
	Password string   `json:"password"`
	Accounts []string `json:"accounts,omitempty"` // 仅任务内使用，不进入settings/报告。
}

type httpBenchRunKey struct{}
type httpBenchStage struct {
	Concurrency       int            `json:"concurrency"`
	StartedAt         string         `json:"startedAt"`
	State             string         `json:"state"`
	Attempted         int            `json:"attempted"`
	Completed         int            `json:"completed"`
	Succeeded         int            `json:"succeeded"`
	Cancelled         int            `json:"cancelled"`
	InFlight          int            `json:"inFlight"`
	ElapsedSeconds    float64        `json:"elapsedSeconds"`
	QPS               float64        `json:"qps"`
	SuccessRate       float64        `json:"successRate"`
	Latency           latencySummary `json:"latency"`
	ConnectionWait    latencySummary `json:"connectionWait"`
	DNS               latencySummary `json:"dns"`
	TCP               latencySummary `json:"tcp"`
	TLS               latencySummary `json:"tls"`
	FirstByte         latencySummary `json:"firstByte"`
	ReusedConnections int            `json:"reusedConnections"`
	Errors            map[string]int `json:"errors"`
	Protocols         map[string]int `json:"protocols"`
	AccountsUsed      int            `json:"accountsUsed"`
	AccountsCompleted int            `json:"accountsCompleted"`
}
type httpBenchState struct {
	Running      bool               `json:"running"`
	RunID        string             `json:"runId"`
	Stage        string             `json:"stage"`
	Error        string             `json:"error"`
	Settings     *httpBenchSettings `json:"settings,omitempty"`
	Results      []httpBenchStage   `json:"results"`
	Current      *httpBenchStage    `json:"current,omitempty"`
	Login        *httpLoginProgress `json:"login,omitempty"`
	AccountModes []string           `json:"accountModes,omitempty"`
}

var httpBenchPath = regexp.MustCompile(`^/api/social/friends\?page=1&pageSize=20$|^/api/social/groups\?limit=20$|^/api/im/conversations\?limit=20$|^/api/im/messages/[1-9][0-9]*\?limit=20$`)

func validateHTTPBench(r httpBenchRequest) error {
	u, err := url.Parse(r.Server)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("服务器只填写http/https站点，不含路径、账号或查询参数")
	}
	if !httpBenchPath.MatchString(r.Path) {
		return errors.New("只允许所列四种只读GET接口")
	}
	if len(r.Levels) < 1 || len(r.Levels) > 8 {
		return errors.New("并发档位需要1至8档")
	}
	previous := 0
	for _, n := range r.Levels {
		if n <= previous || n > 10000 {
			return errors.New("并发档位须严格递增，为1至10000的整数")
		}
		previous = n
	}
	if r.DurationSeconds < 1 || r.DurationSeconds > 120 || r.MaxRequests < 1 || r.MaxRequests > 200000 || r.TimeoutMs < 100 || r.TimeoutMs > 30000 {
		return errors.New("每档时长1至120秒，请求预算1至200000，超时100至30000毫秒")
	}
	return validateHTTPAccounts(r)
}

type httpTraceSample struct {
	mu                                                sync.Mutex
	get, dns, tcp, tls, wrote                         time.Time
	waitMs, dnsMs, tcpMs, tlsMs, firstMs              float64
	hasWait, hasDNS, hasTCP, hasTLS, hasFirst, reused bool
}

func (s *httpTraceSample) trace() *httptrace.ClientTrace {
	return &httptrace.ClientTrace{
		GetConn: func(string) { s.mu.Lock(); defer s.mu.Unlock(); s.get = time.Now() },
		GotConn: func(v httptrace.GotConnInfo) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.waitMs = time.Since(s.get).Seconds() * 1000
			s.hasWait = true
			s.reused = v.Reused
		},
		DNSStart: func(httptrace.DNSStartInfo) { s.mu.Lock(); defer s.mu.Unlock(); s.dns = time.Now() },
		DNSDone: func(httptrace.DNSDoneInfo) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.dnsMs = time.Since(s.dns).Seconds() * 1000
			s.hasDNS = true
		},
		ConnectStart: func(_, _ string) { s.mu.Lock(); defer s.mu.Unlock(); s.tcp = time.Now() },
		ConnectDone: func(_, _ string, _ error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.tcpMs = time.Since(s.tcp).Seconds() * 1000
			s.hasTCP = true
		},
		TLSHandshakeStart: func() { s.mu.Lock(); defer s.mu.Unlock(); s.tls = time.Now() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.tlsMs = time.Since(s.tls).Seconds() * 1000
			s.hasTLS = true
		},
		WroteRequest: func(httptrace.WroteRequestInfo) { s.mu.Lock(); defer s.mu.Unlock(); s.wrote = time.Now() },
		GotFirstResponseByte: func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if !s.wrote.IsZero() {
				s.firstMs = time.Since(s.wrote).Seconds() * 1000
				s.hasFirst = true
			}
		},
	}
}
func benchHTTPClient(concurrency int) *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.Proxy = nil
	t.ForceAttemptHTTP2 = true
	t.MaxIdleConns = concurrency
	t.MaxIdleConnsPerHost = concurrency
	t.MaxConnsPerHost = concurrency
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func runHTTPStage(parent context.Context, settings httpBenchSettings, concurrency int, token string, publish func(httpBenchStage)) httpBenchStage {
	return runHTTPStageTokens(parent, settings, concurrency, []string{token}, publish)
}

// 总并发和预算不乘以账号数；每次请求轮询独立身份，低并发也能覆盖整个账号池。
func runHTTPStageTokens(parent context.Context, settings httpBenchSettings, concurrency int, tokens []string, publish func(httpBenchStage)) httpBenchStage {
	ctx, cancel := context.WithTimeout(parent, time.Duration(settings.DurationSeconds)*time.Second)
	defer cancel()
	client := benchHTTPClient(concurrency)
	defer client.CloseIdleConnections()
	started := time.Now()
	r := httpBenchStage{Concurrency: concurrency, StartedAt: started.UTC().Format(time.RFC3339Nano), State: "running", Errors: map[string]int{}, Protocols: map[string]int{}}
	var mu sync.Mutex
	var unauthorized atomic.Bool
	var total, waits, dns, tcp, tlsTimes, first []float64
	used, completedAccounts := make([]bool, len(tokens)), make([]bool, len(tokens))
	copyMap := func(m map[string]int) map[string]int {
		v := map[string]int{}
		for k, n := range m {
			v[k] = n
		}
		return v
	}
	summary := func(v []float64) latencySummary { return latencies(append([]float64(nil), v...)) }
	snapshot := func() httpBenchStage {
		mu.Lock()
		defer mu.Unlock()
		v := r
		v.ElapsedSeconds = time.Since(started).Seconds()
		v.QPS = float64(v.Completed) / v.ElapsedSeconds
		if v.Completed > 0 {
			v.SuccessRate = float64(v.Succeeded) * 100 / float64(v.Completed)
		}
		v.Latency = summary(total)
		v.ConnectionWait = summary(waits)
		v.DNS = summary(dns)
		v.TCP = summary(tcp)
		v.TLS = summary(tlsTimes)
		v.FirstByte = summary(first)
		v.Errors = copyMap(r.Errors)
		v.Protocols = copyMap(r.Protocols)
		return v
	}
	done := make(chan struct{})
	var updates sync.WaitGroup
	if publish != nil {
		updates.Add(1)
		go func() {
			defer updates.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					publish(snapshot())
				}
			}
		}()
	}
	var workers sync.WaitGroup
	for i := 0; i < min(concurrency, settings.MaxRequests); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				mu.Lock()
				if ctx.Err() != nil || r.Attempted >= settings.MaxRequests {
					mu.Unlock()
					return
				}
				accountIndex := r.Attempted % len(tokens)
				if !used[accountIndex] {
					used[accountIndex] = true
					r.AccountsUsed++
				}
				r.Attempted++
				r.InFlight++
				mu.Unlock()
				begin := time.Now()
				requestCtx, requestCancel := context.WithTimeout(ctx, time.Duration(settings.TimeoutMs)*time.Millisecond)
				sample := &httpTraceSample{}
				req, _ := http.NewRequestWithContext(httptrace.WithClientTrace(requestCtx, sample.trace()), http.MethodGet, settings.Server+settings.Path, nil)
				req.Header.Set("Authorization", "Bearer "+tokens[accountIndex])
				req.Header.Set("Accept", "application/json")
				req.Header.Set("Cache-Control", "no-cache")
				if runID, ok := parent.Value(httpBenchRunKey{}).(string); ok {
					req.Header.Set("X-Loadtest-Run", runID)
				}
				req.Header.Set("X-Loadtest-Concurrency", fmt.Sprint(concurrency))
				resp, err := client.Do(req)
				reason, protocol := "", ""
				if err == nil {
					protocol = resp.Proto
					data, readErr := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
					_ = resp.Body.Close()
					switch {
					case resp.StatusCode == 401:
						reason = "HTTP 401"
						unauthorized.Store(true)
						cancel()
					case readErr != nil:
						err = readErr
					case resp.StatusCode < 200 || resp.StatusCode >= 300:
						reason = fmt.Sprintf("HTTP %d", resp.StatusCode)
					case len(data) > 4<<20:
						reason = "响应超过4MiB"
					case !json.Valid(data):
						reason = "响应不是有效JSON"
					}
				}
				cancelled := false
				if err != nil {
					if ctx.Err() != nil {
						cancelled = true
					} else if requestCtx.Err() != nil {
						reason = "请求超时"
					} else {
						reason = "网络或读取错误"
					}
				}
				requestCancel()
				mu.Lock()
				r.InFlight--
				if cancelled {
					r.Cancelled++
				} else {
					r.Completed++
					if !completedAccounts[accountIndex] {
						completedAccounts[accountIndex] = true
						r.AccountsCompleted++
					}
					total = append(total, time.Since(begin).Seconds()*1000)
					if reason == "" {
						r.Succeeded++
					} else {
						r.Errors[reason]++
					}
					if protocol != "" {
						r.Protocols[protocol]++
					}
					sample.mu.Lock()
					if sample.hasWait {
						waits = append(waits, sample.waitMs)
					}
					if sample.hasDNS {
						dns = append(dns, sample.dnsMs)
					}
					if sample.hasTCP {
						tcp = append(tcp, sample.tcpMs)
					}
					if sample.hasTLS {
						tlsTimes = append(tlsTimes, sample.tlsMs)
					}
					if sample.hasFirst {
						first = append(first, sample.firstMs)
					}
					if sample.reused {
						r.ReusedConnections++
					}
					sample.mu.Unlock()
				}
				mu.Unlock()
			}
		}()
	}
	workers.Wait()
	close(done)
	updates.Wait()
	r.State = "completed"
	if parent.Err() != nil {
		r.State = "stopped"
	}
	if unauthorized.Load() {
		r.State = "unauthorized"
	}
	return snapshot()
}
