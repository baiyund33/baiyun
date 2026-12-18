package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const dashboardAddress = "127.0.0.1:19090"

type dashboardSettings struct {
	ConnectionsOnly    bool   `json:"connectionsOnly"`
	Server             string `json:"server"`
	Mode               string `json:"mode"`
	Users              int    `json:"users"`
	TargetID           int64  `json:"targetId"`
	Prefix             string `json:"prefix"`
	DurationSeconds    int    `json:"durationSeconds"`
	IntervalMs         int    `json:"intervalMs"`
	RampMs             int    `json:"rampMs"`
	TimeoutMs          int    `json:"timeoutMs"`
	DrainSeconds       int    `json:"drainSeconds"`
	LoginConcurrency   int    `json:"loginConcurrency,omitempty"`
	ConnectConcurrency int    `json:"connectConcurrency,omitempty"`
}
type dashboardRequest struct {
	dashboardSettings
	Password       string `json:"password"`
	TargetPhone    string `json:"targetPhone"`
	TargetPassword string `json:"targetPassword"`
	ConfirmData    bool   `json:"confirmData"`
}
type dashboardState struct {
	Running                   bool               `json:"running"`
	RunID                     string             `json:"runId"`
	Stage                     string             `json:"stage"`
	Done                      int                `json:"done"`
	Total                     int                `json:"total"`
	Error                     string             `json:"error"`
	Settings                  *dashboardSettings `json:"settings,omitempty"`
	Report                    *loadReport        `json:"report,omitempty"`
	SetupDiagnosticsSupported bool               `json:"setupDiagnosticsSupported"`
	SetupConcurrencySupported bool               `json:"setupConcurrencySupported"`
}
type dashboard struct {
	burstState  burstState
	burstCancel context.CancelFunc
	httpState   httpBenchState
	httpCancel  context.CancelFunc
	mu          sync.Mutex
	key         string
	state       dashboardState
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func newDashboard() (*dashboard, error) {
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	return &dashboard{key: hex.EncodeToString(secret[:]), state: dashboardState{Stage: "idle"}}, nil
}

func dashboardOptions(request dashboardRequest) (options, error) {
	if request.LoginConcurrency == 0 {
		request.LoginConcurrency = 10
	}
	if request.ConnectConcurrency == 0 {
		request.ConnectConcurrency = 20
	}
	if !request.ConfirmData {
		return options{}, errors.New("请确认本次操作会写入真实测试数据")
	}
	u, err := url.Parse(request.Server)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || (u.Scheme != "http" && u.Scheme != "https") {
		return options{}, errors.New("服务器只填写有效http/https站点地址，不带路径、账号或查询参数")
	}
	if request.Mode != "all" && request.Mode != "prepare" && request.Mode != "run" {
		return options{}, errors.New("模式无效")
	}
	if request.DurationSeconds < 1 || request.DurationSeconds > 600 || (!request.ConnectionsOnly && (request.IntervalMs < 100 || request.IntervalMs > 60000)) ||
		request.TimeoutMs < 500 || request.TimeoutMs > 30000 || request.RampMs < 0 || request.RampMs > 1000 ||
		(!request.ConnectionsOnly && (request.DrainSeconds < 0 || request.DrainSeconds > 30)) {
		return options{}, errors.New("时长、发送间隔、建连间隔或超时参数超出范围")
	}
	// 前缀用于本地清单文件名，即使run模式也必须校验，不允许路径穿越。
	if len(request.Prefix) < 1 || len(request.Prefix) > 16 {
		return options{}, errors.New("账号前缀应为1至16个字母、数字或下划线")
	}
	for _, c := range request.Prefix {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			return options{}, errors.New("账号前缀含无效字符")
		}
	}
	base := strings.TrimRight(request.Server, "/")
	wsURL := *u
	wsURL.Scheme, wsURL.Path = "ws", "/ws"
	if u.Scheme == "https" {
		wsURL.Scheme = "wss"
	}
	// 不同站点/拓扑使用隔离清单，避免把本机账号误用于远端。
	hash := sha256.Sum256([]byte(base + ":" + strconv.FormatInt(request.TargetID, 10)))
	manifest := filepath.Join("tools", "ws-loadtest", fmt.Sprintf("dashboard-%s-%x.local.json", request.Prefix, hash[:6]))
	intervalMs, drainSeconds := request.IntervalMs, request.DrainSeconds
	if request.ConnectionsOnly {
		intervalMs, drainSeconds = 1000, 0
	}
	o, err := parseOptions([]string{"-mode", request.Mode, "-users", strconv.Itoa(request.Users), "-target-id", strconv.FormatInt(request.TargetID, 10),
		"-connections-only=" + strconv.FormatBool(request.ConnectionsOnly),
		"-login-concurrency", strconv.Itoa(request.LoginConcurrency), "-connect-concurrency", strconv.Itoa(request.ConnectConcurrency),
		"-phone-prefix", request.Prefix, "-accounts", manifest, "-user-api", base, "-social-api", base, "-origin", base,
		"-ws", wsURL.String(), "-duration", fmt.Sprintf("%ds", request.DurationSeconds), "-interval", fmt.Sprintf("%dms", intervalMs),
		"-ramp", fmt.Sprintf("%dms", request.RampMs), "-timeout", fmt.Sprintf("%dms", request.TimeoutMs), "-drain", fmt.Sprintf("%ds", drainSeconds)}, io.Discard)
	if err != nil {
		return options{}, err
	}
	secrets := map[string]string{passwordEnvironment: request.Password, targetPasswordEnvironment: request.TargetPassword}
	if _, err := passwordWithLookup(account{}, func(key string) string { return secrets[key] }); err != nil {
		return options{}, err
	}
	if request.TargetID > 0 {
		if strings.TrimSpace(request.TargetPhone) == "" || len(request.TargetPhone) > 20 {
			return options{}, errors.New("集中模式需要目标用户登录账号")
		}
		if _, err := passwordWithLookup(account{PasswordEnv: targetPasswordEnvironment}, func(key string) string { return secrets[key] }); err != nil {
			return options{}, err
		}
	}
	return o, nil
}

func dashboardJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func (d *dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// 仅本机控制工具；拒绝DNS重绑定及外站请求，不对外开放CORS。
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil || (host != "127.0.0.1" && host != "localhost") {
		dashboardJSON(w, 403, map[string]string{"message": "仅允许本机控制"})
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://localhost:3000" && origin != "http://127.0.0.1:3000" {
		dashboardJSON(w, 403, map[string]string{"message": "控制页面来源不允许"})
		return
	}
	if r.Method == "GET" && r.URL.Path == "/ws-loadtest-control/session" {
		dashboardJSON(w, 200, map[string]string{"key": d.key})
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Loadtest-Key")), []byte(d.key)) != 1 {
		dashboardJSON(w, 403, map[string]string{"message": "请先连接本机压测引擎"})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/ws-loadtest-control/http/") {
		d.serveHTTPBench(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/ws-loadtest-control/burst/") {
		d.serveBurst(w, r)
		return
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/ws-loadtest-control/status":
		d.mu.Lock()
		state := d.state
		state.SetupConcurrencySupported = true
		state.SetupDiagnosticsSupported = true
		d.mu.Unlock()
		dashboardJSON(w, 200, state)
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/start":
		var request dashboardRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			dashboardJSON(w, 400, map[string]string{"message": "请求格式无效"})
			return
		}
		o, err := dashboardOptions(request)
		if err != nil {
			dashboardJSON(w, 400, map[string]string{"message": err.Error()})
			return
		}
		d.mu.Lock()
		if d.state.Running || d.httpState.Running || d.burstState.Running {
			d.mu.Unlock()
			dashboardJSON(w, 409, map[string]string{"message": "已有任务运行，请先停止"})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		id := newRunID()
		settings := request.dashboardSettings
		if settings.ConnectionsOnly {
			settings.LoginConcurrency, settings.ConnectConcurrency = o.loginConcurrency, o.connectConcurrency
		}
		d.cancel = cancel
		d.state = dashboardState{Running: true, RunID: id, Stage: "preparing", Settings: &settings}
		d.wg.Add(1)
		d.mu.Unlock()
		go d.execute(ctx, cancel, request, o, id)
		dashboardJSON(w, 202, map[string]string{"runId": id})
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/stop":
		var request struct {
			RunID string `json:"runId"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
			dashboardJSON(w, 400, map[string]string{"message": "任务ID无效"})
			return
		}
		d.mu.Lock()
		if request.RunID == "" || request.RunID != d.state.RunID {
			d.mu.Unlock()
			dashboardJSON(w, 409, map[string]string{"message": "任务已变化，请刷新状态"})
			return
		}
		if d.cancel != nil && d.state.Running {
			d.state.Stage = "stopping"
			d.cancel()
		}
		d.mu.Unlock()
		dashboardJSON(w, 200, map[string]bool{"stopping": true})
	default:
		dashboardJSON(w, 404, map[string]string{"message": "接口不存在"})
	}
}

func (d *dashboard) execute(ctx context.Context, cancel context.CancelFunc, request dashboardRequest, o options, id string) {
	defer d.wg.Done()
	defer cancel()
	api := newAPI(o.timeout)
	api.credentials = map[string]string{passwordEnvironment: request.Password, targetPhoneEnvironment: request.TargetPhone, targetPasswordEnvironment: request.TargetPassword}
	defer api.client.CloseIdleConnections()
	defer func() { api.credentials = nil }()
	o.preparationProgress = func(stage string, done, total int) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if ctx.Err() == nil {
			d.state.Stage, d.state.Done, d.state.Total = stage, done, total
		}
	}
	o.loadProgress = func(report loadReport) {
		d.mu.Lock()
		defer d.mu.Unlock()
		if ctx.Err() == nil {
			d.state.Stage = report.Status
		}
		d.state.Report = &report
	}
	var report *loadReport
	err := func() error {
		if o.mode != "run" {
			if err := prepare(ctx, o, api); err != nil {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if o.mode == "prepare" {
			return nil
		}
		manifest, err := readAccountsWithLookup(o.accounts, o.users, api.environment)
		if err != nil {
			return err
		}
		d.mu.Lock()
		d.state.Stage, d.state.Done, d.state.Total = "connecting", 0, 0
		d.mu.Unlock()
		value, runErr := runLoad(ctx, o, api, manifest.Accounts[:o.users], id)
		report = &value
		if err := writeJSON(filepath.Join("tools", "ws-loadtest", "results", id+".json"), value); err != nil {
			return errors.New("报告保存失败")
		}
		return runErr
	}()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.Running, d.state.Stage, d.cancel = false, "completed", nil
	if report != nil {
		d.state.Report = report
	}
	if err != nil {
		d.state.Stage, d.state.Error = "failed", err.Error()
	}
	if ctx.Err() != nil {
		d.state.Stage, d.state.Error = "stopped", "任务已停止或达到控制服务30分钟上限"
	}
}

func serveDashboard(ctx context.Context) int {
	d, err := newDashboard()
	if err != nil {
		fmt.Println("控制服务初始化失败")
		return 1
	}
	listener, err := net.Listen("tcp", dashboardAddress)
	if err != nil {
		fmt.Println("本机19090端口不可用，请检查是否已启动压测引擎")
		return 1
	}
	server := &http.Server{Handler: d, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go func() {
		<-ctx.Done()
		d.mu.Lock()
		if d.cancel != nil {
			d.cancel()
		}
		if d.httpCancel != nil {
			d.httpCancel()
		}
		if d.burstCancel != nil {
			d.burstCancel()
		}
		d.mu.Unlock()
		shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Println("WS压测引擎已就绪：127.0.0.1:19090；本地前端打开 http://localhost:3000/loadtest/ws")
	err = server.Serve(listener)
	d.wg.Wait()
	if err != nil && err != http.ErrServerClosed {
		fmt.Println("控制服务已退出")
		return 1
	}
	return 0
}
