package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// 全部流量只进入httptest本机临时服务，不访问项目中的API、数据库或真实账号。
type mockPeer struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (p *mockPeer) write(v any) error { p.mu.Lock(); defer p.mu.Unlock(); return p.conn.WriteJSON(v) }

type mockService struct {
	mu                                  sync.Mutex
	server                              *httptest.Server
	users                               map[string]int64
	connections                         map[int64]*mockPeer
	friends                             map[int64]map[int64]bool
	applications                        map[int64][2]int64
	nextMessage                         int64
	omitReceive, omitAck, businessError bool
	messageSeen                         chan struct{}
	allowedOrigin                       string
}

func newMock(t *testing.T) *mockService {
	t.Helper()
	s := &mockService{users: make(map[string]int64), connections: make(map[int64]*mockPeer),
		friends: make(map[int64]map[int64]bool), applications: make(map[int64][2]int64)}
	s.server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(func() {
		s.mu.Lock()
		for _, p := range s.connections {
			_ = p.conn.Close()
		}
		s.mu.Unlock()
		s.server.Close()
	})
	return s
}
func (s *mockService) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/ws" {
		s.websocket(w, r)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	encode := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if r.URL.Path == "/api/user/register" || r.URL.Path == "/api/user/login" {
		var input struct{ Phone, Password string }
		_ = json.NewDecoder(r.Body).Decode(&input)
		if input.Password != "Test-password" {
			w.WriteHeader(401)
			return
		}
		id := s.users[input.Phone]
		if r.URL.Path == "/api/user/register" {
			if id != 0 {
				w.WriteHeader(409)
				return
			}
			for _, existingID := range s.users {
				if existingID >= id {
					id = existingID + 1
				}
			}
			if id == 0 {
				id = 1
			}
			s.users[input.Phone] = id
			encode(map[string]any{"id": id})
			return
		}
		if id == 0 {
			w.WriteHeader(401)
			return
		}
		encode(map[string]any{"id": id, "accessToken": fmt.Sprintf("test-token-%d", id), "accessExpire": time.Now().Add(time.Hour).Unix()})
		return
	}
	owner, _ := strconv.ParseInt(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer test-token-"), 10, 64)
	if owner <= 0 {
		w.WriteHeader(401)
		return
	}
	switch r.URL.Path {
	case "/api/social/friends":
		list := make([]map[string]int64, 0)
		for id, exists := range s.friends[owner] {
			if exists {
				list = append(list, map[string]int64{"friendUserId": id})
			}
		}
		encode(map[string]any{"friends": list, "total": len(list)})
	case "/api/social/friend/apply":
		var input struct {
			ToUserID int64 `json:"toUserId"`
		}
		_ = json.NewDecoder(r.Body).Decode(&input)
		pair := [2]int64{owner, input.ToUserID}
		for _, old := range s.applications {
			if old == pair {
				w.WriteHeader(409)
				return
			}
		}
		id := int64(len(s.applications) + 1)
		s.applications[id] = pair
		encode(map[string]any{"id": id})
	case "/api/social/friend/applications":
		list := make([]map[string]any, 0)
		for id, pair := range s.applications {
			if pair[1] == owner {
				list = append(list, map[string]any{"id": id, "fromUserId": pair[0], "status": 0})
			}
		}
		encode(map[string]any{"applications": list, "total": len(list)})
	default:
		id, _ := strconv.ParseInt(strings.TrimPrefix(r.URL.Path, "/api/social/friend/applications/"), 10, 64)
		pair, exists := s.applications[id]
		if !exists || pair[1] != owner {
			w.WriteHeader(403)
			return
		}
		for _, user := range pair {
			if s.friends[user] == nil {
				s.friends[user] = make(map[int64]bool)
			}
		}
		s.friends[pair[0]][pair[1]], s.friends[pair[1]][pair[0]] = true, true
		encode(map[string]any{"id": id, "status": 1})
	}
}
func (s *mockService) websocket(w http.ResponseWriter, r *http.Request) {
	protocols := websocket.Subprotocols(r)
	origin := s.allowedOrigin
	if origin == "" {
		origin = "http://localhost:3000"
	}
	if len(protocols) != 2 || protocols[0] != "baiyun" || r.Header.Get("Origin") != origin {
		w.WriteHeader(401)
		return
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(protocols[1], "test-token-"), 10, 64)
	if id <= 0 {
		w.WriteHeader(401)
		return
	}
	u := websocket.Upgrader{Subprotocols: []string{"baiyun"}, CheckOrigin: func(*http.Request) bool { return true }}
	s.mu.Lock()
	conn, err := u.Upgrade(w, r, nil)
	if err != nil {
		s.mu.Unlock()
		return
	}
	peer := &mockPeer{conn: conn}
	s.connections[id] = peer
	s.mu.Unlock()
	defer conn.Close()
	for {
		var input struct {
			To      int64  `json:"toUserId"`
			Content string `json:"content"`
		}
		if conn.ReadJSON(&input) != nil {
			return
		}
		s.mu.Lock()
		target := s.connections[input.To]
		s.nextMessage++
		messageID := s.nextMessage
		omitReceive, omitAck, business := s.omitReceive, s.omitAck, s.businessError
		seen := s.messageSeen
		s.mu.Unlock()
		if business {
			_ = peer.write(map[string]string{"type": "error", "message": "denied"})
			continue
		}
		frame := serverMessage{Type: "chat", ID: fmt.Sprintf("%024x", messageID), From: id, To: input.To, Content: input.Content}
		if !omitReceive && target != nil {
			_ = target.write(frame)
		}
		if !omitAck {
			frame.Delivery = "forwarded"
			_ = peer.write(frame)
		}
		if seen != nil {
			select {
			case seen <- struct{}{}:
			default:
			}
		}
	}
}
func testOptions(t *testing.T, s *mockService, users int) options {
	t.Helper()
	o, err := parseOptions([]string{"-users", strconv.Itoa(users)}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	o.accounts = filepath.Join(t.TempDir(), "accounts.local.json")
	o.phonePrefix = "lt_test"
	o.userAPI, o.socialAPI = s.server.URL, s.server.URL
	o.wsURL = "ws" + strings.TrimPrefix(s.server.URL, "http") + "/ws"
	o.duration, o.interval, o.ramp, o.timeout, o.drain = 100*time.Millisecond, time.Hour, 0, time.Second, 100*time.Millisecond
	t.Setenv(passwordEnvironment, "Test-password")
	return o
}
func seedMock(s *mockService, count int) []account {
	entries := make([]account, count)
	for i := range entries {
		entries[i] = account{Phone: fmt.Sprintf("test%04d", i), ID: int64(i + 1)}
		s.users[entries[i].Phone] = entries[i].ID
	}
	return entries
}

func TestConfiguration(t *testing.T) {
	o, err := parseOptions(nil, io.Discard)
	if err != nil || o.users != 100 || o.interval != 5*time.Second || o.mode != "all" || o.phonePrefix != "loadtest" {
		t.Fatal("默认参数不正确", err)
	}
	for _, args := range [][]string{{"-users", "3"}, {"-users", "0"}, {"-interval", "0s"}, {"-duration", "-1s"},
		{"-mode", "prepare", "-phone-prefix", ""}, {"-mode", "prepare", "-phone-prefix", strings.Repeat("x", 17)},
		{"-mode", "unknown"}, {"-user-api", "http://user:password@localhost:8888"},
		{"-ws", "ws://localhost/ws?token=secret"}, {"-users", "10000", "-duration", "1h", "-interval", "1ms"}} {
		if _, err := parseOptions(args, io.Discard); err == nil {
			t.Fatalf("应拒绝参数 %v", args)
		}
	}
}

func TestPrepareAndReuse(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 4)
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	for n := 0; n < 2; n++ {
		if err := prepare(context.Background(), o, api); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := readAccounts(o.accounts, 4)
	if err != nil || len(manifest.Accounts) != 4 {
		t.Fatal(err)
	}
	s.mu.Lock()
	valid := len(s.users) == 4 && s.friends[1][2] && s.friends[2][1] && s.friends[3][4] && s.friends[4][3]
	s.mu.Unlock()
	if !valid {
		t.Fatal("准备/重复执行没有建立预期双向关系")
	}
	data, _ := os.ReadFile(o.accounts)
	if strings.Contains(string(data), "Test-password") || strings.Contains(string(data), "test-token") {
		t.Fatal("账号文件泄露凭据")
	}
	// 模拟上次已申请但还没接受：重跑要找到既有申请并接受。
	s.mu.Lock()
	s.friends[1][2], s.friends[2][1] = false, false
	s.mu.Unlock()
	if err := prepare(context.Background(), o, api); err != nil {
		t.Fatal(err)
	}
	o.users = 2
	if err := prepare(context.Background(), o, api); err != nil {
		t.Fatal(err)
	}
	if preserved, err := readAccounts(o.accounts, 4); err != nil || len(preserved.Accounts) != 4 {
		t.Fatal("降低人数不应截断清单", err)
	}
	o.phonePrefix = "other"
	if prepare(context.Background(), o, api) == nil {
		t.Fatal("不允许覆盖不同批次清单")
	}
}

func TestDefaultEntryPreparesThenLoads(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 4)
	reportPath := filepath.Join(t.TempDir(), "report.json")
	args := []string{"-users", "4", "-accounts", o.accounts, "-report", reportPath,
		"-user-api", o.userAPI, "-social-api", o.socialAPI, "-ws", o.wsURL,
		"-duration", "100ms", "-interval", "1h", "-ramp", "0s"}
	// 不传mode、phone-prefix；与IDE直接运行main的默认行为一致。
	if code := execute(args); code != 0 {
		t.Fatalf("自动准备并压测失败，退出码%d", code)
	}
	manifest, err := readAccounts(o.accounts, 4)
	if err != nil || manifest.Accounts[0].Phone != "loadtest0000" {
		t.Fatal("默认入口没有生成账号", err)
	}
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var report loadReport
	if json.Unmarshal(data, &report) != nil || report.Status != "passed" || report.Connected != 4 || report.Received != 4 {
		t.Fatalf("默认入口未完成好友准备和真实模拟收发：%s", data)
	}
	// 准备失败立即停止，不能用不完整账号继续发送。
	s2 := newMock(t)
	o2 := testOptions(t, s2, 2)
	t.Setenv(passwordEnvironment, "wrong-test-password")
	args = []string{"-users", "2", "-accounts", o2.accounts, "-user-api", o2.userAPI, "-social-api", o2.socialAPI, "-ws", o2.wsURL}
	if code := execute(args); code != 1 {
		t.Fatalf("准备失败应退出，实际%d", code)
	}
	s2.mu.Lock()
	connected := len(s2.connections)
	s2.mu.Unlock()
	if connected != 0 {
		t.Fatal("准备失败后不应连接WS")
	}
}

func TestHubPreparesHundredFriendsAndReceives(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 100)
	o.targetID = 17
	s.users["existing-hub"] = 17
	t.Setenv(targetPhoneEnvironment, "existing-hub")
	t.Setenv(targetPasswordEnvironment, "Test-password")
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	if err := prepare(context.Background(), o, api); err != nil {
		t.Fatal(err)
	}
	manifest, err := readAccounts(o.accounts, o.users)
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	valid := len(s.users) == 101 && len(s.friends[17]) == 100
	for _, entry := range manifest.Accounts {
		if entry.ID == 17 || !s.friends[entry.ID][17] || len(s.friends[entry.ID]) != 1 {
			valid = false
		}
	}
	s.mu.Unlock()
	if !valid {
		t.Fatal("应建立100人与17的双向好友，不能仍是50对配对好友")
	}
	report, err := runLoad(context.Background(), o, api, manifest.Accounts, "mock-hub-100")
	if err != nil || report.Status != "passed" || report.Topology != "hub" || report.TargetUserID != 17 ||
		report.Users != 100 || report.Connected != 101 || report.ExpectedConnections != 101 || report.Received != 100 || report.Acknowledged != 100 {
		t.Fatalf("集中接收结果不符：%+v err=%v", report, err)
	}
	// 重复准备不新增账号/好友，也不要求用户手动处理申请。
	if err := prepare(context.Background(), o, api); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	total := len(s.users)
	s.mu.Unlock()
	if total != 101 {
		t.Fatal("重跑不应生成额外账号")
	}
}

func TestHubRejectsWrongTargetBeforeCreatingAccounts(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 2)
	o.users = 3
	o.targetID = 17
	s.users["wrong-target"] = 18
	t.Setenv(targetPhoneEnvironment, "wrong-target")
	t.Setenv(targetPasswordEnvironment, "Test-password")
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	if prepare(context.Background(), o, api) == nil {
		t.Fatal("目标ID不匹配时必须失败")
	}
	s.mu.Lock()
	count := len(s.users)
	connected := len(s.connections)
	s.mu.Unlock()
	if count != 1 || connected != 0 {
		t.Fatal("目标错误时不应创建测试账号或连接WS")
	}
	if _, err := parseOptions([]string{"-target-id", "17", "-users", "3"}, io.Discard); err != nil {
		t.Fatal("hub允许奇数发送用户", err)
	}
	if _, err := parseOptions([]string{"-target-id", "-1"}, io.Discard); err == nil {
		t.Fatal("应拒绝负数目标ID")
	}
}

func TestHundredUsersReceiveIndependently(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 100)
	entries := seedMock(s, 100)
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	report, err := runLoad(context.Background(), o, api, entries, "mock-100")
	if err != nil || report.Status != "passed" || report.Connected != 100 || report.Written != 100 || report.Received != 100 || report.Acknowledged != 100 {
		t.Fatalf("100个模拟客户端结果不符：%+v err=%v", report, err)
	}
	if report.ReceiveLatency.Samples != 100 || report.MissingReceive != 0 {
		t.Fatal("实收延迟/计数不符")
	}
}

func TestForwardedDoesNotProveReceive(t *testing.T) {
	s := newMock(t)
	s.omitReceive = true
	o := testOptions(t, s, 2)
	entries := seedMock(s, 2)
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	report, err := runLoad(context.Background(), o, api, entries, "mock-no-receive")
	if err == nil || report.Status != "failed" || report.Forwarded != 2 || report.Received != 0 || report.MissingReceive != 2 {
		t.Fatalf("错误把forwarded当实收：%+v", report)
	}
}

func TestMissingAckAndBusinessErrors(t *testing.T) {
	for _, business := range []bool{false, true} {
		t.Run(strconv.FormatBool(business), func(t *testing.T) {
			s := newMock(t)
			s.omitAck = !business
			s.businessError = business
			o := testOptions(t, s, 2)
			o.timeout = 40 * time.Millisecond
			entries := seedMock(s, 2)
			api := newAPI(time.Second)
			defer api.client.CloseIdleConnections()
			report, err := runLoad(context.Background(), o, api, entries, "mock-fail")
			if err == nil || report.Status != "failed" {
				t.Fatal("异常不应通过")
			}
			if business && report.BusinessErrors != 2 || !business && (report.AckTimeouts != 2 || report.Received != 2) {
				t.Fatalf("异常分类不符：%+v", report)
			}
		})
	}
}

func TestCancellationAndDuplicateIdentity(t *testing.T) {
	s := newMock(t)
	o := testOptions(t, s, 2)
	entries := seedMock(s, 2)
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	report, err := runLoad(ctx, o, api, entries, "mock-cancel")
	if err == nil || report.Status != "interrupted" {
		t.Fatalf("取消分类不符：%+v", report)
	}
	entries[1] = entries[0]
	report, err = runLoad(context.Background(), o, api, entries, "mock-duplicate-user")
	if err == nil || report.Connected != 0 || report.Status != "setup_failed" {
		t.Fatalf("重复身份不应建连接：%+v", report)
	}
	entries[1] = account{Phone: "test0001", ID: 2}
	seen := make(chan struct{}, 1)
	s.mu.Lock()
	s.messageSeen = seen
	s.mu.Unlock()
	active, stop := context.WithCancel(context.Background())
	defer stop()
	finished := make(chan loadReport, 1)
	go func() { result, _ := runLoad(active, o, api, entries, "mock-active-cancel"); finished <- result }()
	select {
	case <-seen:
		stop()
	case <-time.After(3 * time.Second):
		t.Fatal("模拟发送未开始")
	}
	select {
	case result := <-finished:
		if result.Status != "interrupted" || result.Attempted == 0 {
			t.Fatalf("运行中取消分类不符：%+v", result)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后未释放读写任务")
	}
}

func TestMeasurementsValidateAndDeduplicate(t *testing.T) {
	m := newMeasurements()
	m.begin("batch:1", 1, 2)
	m.writeResult("batch:1", nil)
	ack := serverMessage{Type: "chat", ID: fmt.Sprintf("%024x", 1), From: 1, To: 2, Content: "batch:1", Delivery: "forwarded"}
	m.observe(1, ack)
	m.observe(1, ack)
	ack.Delivery = ""
	m.observe(2, ack)
	m.observe(2, ack)
	ack.From = 3
	m.observe(2, ack)
	r := m.snapshot()
	if r.Acknowledged != 1 || r.Received != 1 || r.DuplicateAck != 1 || r.DuplicateReceive != 1 || r.InvalidFrames != 1 {
		t.Fatalf("重复和归属校验不符：%+v", r)
	}
	if !m.complete() {
		t.Fatal("收齐后应完成")
	}
	if latencies([]float64{3, 1, 2, 100}).P95 != 100 {
		t.Fatal("分位数计算不符")
	}
	other := newMeasurements()
	other.begin("other", 1, 2)
	other.writeResult("other", nil)
	ack.From, ack.Content, ack.Delivery = 1, "other", "forwarded"
	other.observe(1, ack)
	ack.ID, ack.Delivery = fmt.Sprintf("%024x", 2), ""
	other.observe(2, ack)
	if other.snapshot().IDMismatches != 1 {
		t.Fatal("双方返回不同消息ID必须报告异常")
	}
}

func TestHTTPErrorRedactionAndNoRedirect(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte("secret-token-and-password"))
	}))
	defer s.Close()
	api := newAPI(time.Second)
	defer api.client.CloseIdleConnections()
	err := api.call(context.Background(), "GET", s.URL, "/", "test-only-token", nil, new(any))
	if err == nil || strings.Contains(err.Error(), "secret-token") || strings.Contains(err.Error(), "test-only-token") {
		t.Fatal("错误泄露了响应或凭据")
	}
	targetCalls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { targetCalls++ }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) }))
	defer redirect.Close()
	if api.call(context.Background(), "GET", redirect.URL, "/", "test-only-token", nil, nil) == nil || targetCalls != 0 {
		t.Fatal("不应跟随重定向转发凭据")
	}
}

func TestAccountsRejectDuplicatesAndMissingPasswords(t *testing.T) {
	t.Setenv(passwordEnvironment, "Test-password")
	path := filepath.Join(t.TempDir(), "accounts.local.json")
	if err := writeJSON(path, accountFile{Version: 1, Accounts: []account{{Phone: "a"}, {Phone: "a"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := readAccounts(path, 2); err == nil {
		t.Fatal("重复账号应拒绝")
	}
	if err := writeJSON(path, accountFile{Version: 1, Accounts: []account{{Phone: "a"}, {Phone: "b", PasswordEnv: "UNSET_LOADTEST_PASSWORD"}}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNSET_LOADTEST_PASSWORD", "")
	if _, err := readAccounts(path, 2); err == nil {
		t.Fatal("缺少密码应拒绝")
	}
	if err := writeJSON(path, map[string]any{"version": 1, "accounts": []any{map[string]any{"phone": "a", "password": "must-not-read"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := readAccounts(path, 1); err == nil {
		t.Fatal("明文密码字段不应被接受")
	}
}
