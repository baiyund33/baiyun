package main

// 独立的定速消息压力场景。复用真实登录、WS协议与双端核验，不修改正式消息链路。
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type burstPhase struct {
	Name    string `json:"name"`
	Rate    int    `json:"rate"`
	Seconds int    `json:"seconds"`
}

// 保留有界总量；30万用于3000/s持续100秒，避免无界保留审计样本。
const maxBurstMessages = 300000

type burstConfig struct {
	WaitFor          string       `json:"waitFor,omitempty"`
	MaxInFlight      int          `json:"maxInFlight,omitempty"`
	UserAPI          string       `json:"userApi"`
	SocialAPI        string       `json:"socialApi"`
	HistoryAPI       string       `json:"historyApi"`
	WS               string       `json:"ws"`
	Origin           string       `json:"origin"`
	Prefix           string       `json:"prefix"`
	Start            int          `json:"start"`
	Users            int          `json:"users"`
	SetupConcurrency int          `json:"setupConcurrency"`
	TimeoutMs        int          `json:"timeoutMs"`
	DrainSeconds     int          `json:"drainSeconds"`
	PayloadBytes     int          `json:"payloadBytes"`
	AuditPages       int          `json:"auditPages"`
	EnsureFriends    bool         `json:"ensureFriends"`
	Phases           []burstPhase `json:"phases"`
}
type burstRequest struct {
	burstConfig
	Password    string `json:"password"`
	ConfirmData bool   `json:"confirmData"`
}
type burstStage struct {
	Accepted          int            `json:"accepted"`
	PublishUnknown    int            `json:"publishUnknown"`
	InFlightLimited   int            `json:"inFlightLimited"`
	AcceptanceLatency latencySummary `json:"acceptanceLatency"`
	MaxScheduleLagMs  float64        `json:"maxScheduleLagMs"`
	Name              string         `json:"name"`
	Rate              int            `json:"rate"`
	Seconds           int            `json:"seconds"`
	StartedAt         string         `json:"startedAt"`
	Elapsed           float64        `json:"elapsed"`
	Planned           int            `json:"planned"`
	Offered           int            `json:"offered"`
	Busy              int            `json:"busy"`
	GeneratorLate     int            `json:"generatorLate"`
	Written           int            `json:"written"`
	Ack               int            `json:"ack"`
	Received          int            `json:"received"`
	AckTimeouts       int            `json:"ackTimeouts"`
	LateAck           int            `json:"lateAck"`
	WriteErrors       int            `json:"writeErrors"`
	BusinessErrors    int            `json:"businessErrors"`
	AckLatency        latencySummary `json:"ackLatency"`
	ReceiveLatency    latencySummary `json:"receiveLatency"`
}
type burstPoint struct {
	Accepted            int `json:"accepted"`
	AcceptedPendingSave int `json:"acceptedPendingSave"`

	Seconds        float64 `json:"seconds"`
	Phase          string  `json:"phase"`
	Written        int     `json:"written"`
	Ack            int     `json:"ack"`
	Received       int     `json:"received"`
	PendingAck     int     `json:"pendingAck"`
	PendingReceive int     `json:"pendingReceive"`
}
type burstAudit struct {
	Scope            string            `json:"scope,omitempty"`
	PagesScanned     int               `json:"pagesScanned"`
	RecordsScanned   int               `json:"recordsScanned"`
	BoundaryReached  int               `json:"boundaryReached"`
	Ranges           []burstAuditRange `json:"ranges,omitempty"`
	IDMismatches     int               `json:"idMismatches"`
	Enabled          bool              `json:"enabled"`
	Conversations    int               `json:"conversations"`
	Complete         int               `json:"complete"`
	Truncated        int               `json:"truncated"`
	Errors           int               `json:"errors"`
	Matched          int               `json:"matched"`
	Duplicates       int               `json:"duplicates"`
	NotFound         int               `json:"notFound"`
	Unresolved       int               `json:"unresolved"`
	AckNotFound      int               `json:"ackNotFound"`
	UnackedPersisted int               `json:"unackedPersisted"`
}
type burstReport struct {
	PeakInFlight int64 `json:"peakInFlight"`

	StatisticsVersion     int              `json:"statisticsVersion"`
	PercentilesFinal      bool             `json:"percentilesFinal"`
	Generator             []generatorPoint `json:"generator"`
	OutOfOrder            int              `json:"outOfOrder"`
	BusinessFailureCounts map[string]int   `json:"businessFailureCounts"`
	RunID                 string           `json:"runId"`
	Status                string           `json:"status"`
	StartedAt             string           `json:"startedAt"`
	Error                 string           `json:"error"`
	Config                burstConfig      `json:"config"`
	Connected             int              `json:"connected"`
	Phase                 string           `json:"phase"`
	Stages                []burstStage     `json:"stages"`
	Points                []burstPoint     `json:"points"`
	Messages              loadReport       `json:"messages"`
	Audit                 burstAudit       `json:"audit"`
	Failures              []setupFailure   `json:"failures"`
	RecoverySeconds       float64          `json:"recoverySeconds"`
}
type burstState struct {
	Running        bool         `json:"running"`
	RunID          string       `json:"runId"`
	Report         *burstReport `json:"report,omitempty"`
	Supported      bool         `json:"supported"`
	KafkaSupported bool         `json:"kafkaSupported"`
}

func (r burstReport) hasFailures() bool {
	if r.Messages.hasFailures() || r.OutOfOrder+r.Audit.Errors+r.Audit.Truncated+r.Audit.Duplicates+r.Audit.NotFound+r.Audit.Unresolved+r.Audit.IDMismatches > 0 {
		return true
	}
	for _, s := range r.Stages {
		if s.Busy+s.GeneratorLate+s.InFlightLimited > 0 {
			return true
		}
	}
	return false
}

type burstItem struct {
	stage        int
	timedOut     bool
	acknowledged bool
	slotReleased bool
}
type burstMeter struct {
	auditBounds  map[int64]burstAuditRange // 发压前写入，发压/核验期间只读。
	mu           sync.Mutex
	report       burstReport
	items        map[string]*burstItem
	m            *measurements
	started      time.Time
	active       atomic.Int64
	inFlight     atomic.Int64
	lastReceived map[int64]int
	sampler      generatorSampler
}

func burstFailure(stage string, index int, userID int64, started time.Time, err error) setupFailure {
	r := loadReport{}
	recordSetupFailure(&r, stage, index-1, userID, time.Since(started), err, 0, "setup")
	return r.SetupFailures[0]
}

func validateBurst(c burstConfig) error {
	if c.WaitFor != "" && c.WaitFor != "stored" && c.WaitFor != "accepted" {
		return errors.New("waitFor只能为stored或accepted")
	}
	if c.MaxInFlight < 0 || c.MaxInFlight > 20000 {
		return errors.New("maxInFlight需0～20000，0沿用账号数")
	}

	if c.Users < 2 || c.Users > 2000 || c.Users%2 != 0 || c.Start < 1 || c.Start+c.Users > 1000000 || c.SetupConcurrency < 1 || c.SetupConcurrency > 100 || c.TimeoutMs < 100 || c.TimeoutMs > 30000 || c.DrainSeconds < 1 || c.DrainSeconds > 120 || c.PayloadBytes < 96 || c.PayloadBytes > 1000 || c.AuditPages < 0 || c.AuditPages > 100 {
		return errors.New("用户为2～2000偶数；准备并发1～100；超时100～30000ms；排空1～120秒；正文96～1000字节；历史核验0～100页")
	}
	if len(c.Prefix) < 1 || len(c.Prefix) > 12 {
		return errors.New("账号前缀需1～12位")
	}
	for _, r := range c.Prefix {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return errors.New("账号前缀只允许字母数字下划线")
		}
	}
	for _, e := range []struct {
		value, schemes string
		path           bool
	}{{c.UserAPI, "http,https", false}, {c.SocialAPI, "http,https", false}, {c.HistoryAPI, "http,https", false}, {c.WS, "ws,wss", true}, {c.Origin, "http,https", false}} {
		u, err := url.Parse(e.value)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !strings.Contains(","+e.schemes+",", ","+u.Scheme+",") || (!e.path && u.Path != "" && u.Path != "/") {
			return errors.New("服务URL格式不正确，API/Origin不带路径或凭据")
		}
	}
	if len(c.Phases) < 1 || len(c.Phases) > 12 {
		return errors.New("需要1～12个阶段")
	}
	total, seconds := 0, 0
	for _, p := range c.Phases {
		if len(p.Name) < 1 || len(p.Name) > 40 || p.Rate < 0 || p.Rate > 10000 || p.Seconds < 1 || p.Seconds > 600 {
			return errors.New("阶段名称1～40字节，速率0～10000条/秒，时长1～600秒")
		}
		total += p.Rate * p.Seconds
		seconds += p.Seconds
	}
	if total < 1 || total > maxBurstMessages || seconds > 1200 {
		return fmt.Errorf("计划消息需1～%d条，总发送窗口不超过1200秒", maxBurstMessages)
	}
	return nil
}

// 运行快照只复制阶段/时间序列和增量计数，不处理全部消息历史。
func (b *burstMeter) copyReportLocked() burstReport {
	r := b.report
	r.StatisticsVersion = 3
	r.BusinessFailureCounts = make(map[string]int, len(b.report.BusinessFailureCounts))
	for k, v := range b.report.BusinessFailureCounts {
		r.BusinessFailureCounts[k] = v
	}
	r.Stages = append([]burstStage(nil), r.Stages...)
	r.Points = append([]burstPoint(nil), r.Points...)
	r.Generator = append([]generatorPoint(nil), r.Generator...)
	r.Failures = append([]setupFailure(nil), r.Failures...)
	r.Config.Phases = append([]burstPhase(nil), r.Config.Phases...)
	return r
}
func (b *burstMeter) decorate(r burstReport) burstReport {
	r.Messages.Users, r.Messages.ExpectedConnections = r.Config.Users, r.Config.Users
	r.Messages.Connected, r.Messages.RunID, r.Messages.Status = r.Connected, r.RunID, r.Status
	r.Messages.Topology = "burst-pairs"
	r.Messages.ElapsedSeconds = time.Since(b.started).Seconds()
	var seconds int
	for i := range r.Stages {
		if r.Stages[i].Elapsed == 0 && r.Stages[i].StartedAt != "" {
			if t, e := time.Parse(time.RFC3339Nano, r.Stages[i].StartedAt); e == nil {
				r.Stages[i].Elapsed = min(time.Since(t).Seconds(), float64(r.Stages[i].Seconds))
			}
		}
		r.Messages.PlannedMaxMessages += r.Stages[i].Planned
		r.Messages.SendWindowSeconds += r.Stages[i].Elapsed
		seconds += r.Stages[i].Seconds
	}
	if r.Messages.SendWindowSeconds > 0 {
		r.Messages.ActualWritesPerSecond = float64(r.Messages.Written) / r.Messages.SendWindowSeconds
	}
	if seconds > 0 {
		r.Messages.TargetMessagesPerSecond = float64(r.Messages.PlannedMaxMessages) / float64(seconds)
	}
	return r
}
func (b *burstMeter) liveSnapshot() burstReport {
	b.mu.Lock()
	r := b.copyReportLocked()
	r.Messages = b.m.progress()
	b.mu.Unlock()
	return b.decorate(r)
}
func (b *burstMeter) snapshot() burstReport {
	b.mu.Lock()
	r := b.copyReportLocked()
	var accepted, ack, recv []latencySample
	r.Messages, accepted, ack, recv = b.m.capture()
	b.mu.Unlock()
	// 最终只做一次精确汇总；所有分组、排序在共享锁外进行。
	r.PercentilesFinal = true
	r.Messages.AcceptanceLatency = latencies(sampleValues(accepted))
	r.Messages.AckLatency, r.Messages.ReceiveLatency = latencies(sampleValues(ack)), latencies(sampleValues(recv))
	byAccepted := make([][]float64, len(r.Stages))
	for _, s := range accepted {
		if s.stage >= 0 && s.stage < len(byAccepted) {
			byAccepted[s.stage] = append(byAccepted[s.stage], s.ms)
		}
	}
	byAck, byRecv := make([][]float64, len(r.Stages)), make([][]float64, len(r.Stages))
	for _, s := range ack {
		if s.stage >= 0 && s.stage < len(byAck) {
			byAck[s.stage] = append(byAck[s.stage], s.ms)
		}
	}
	for _, s := range recv {
		if s.stage >= 0 && s.stage < len(byRecv) {
			byRecv[s.stage] = append(byRecv[s.stage], s.ms)
		}
	}
	for i := range r.Stages {
		r.Stages[i].AcceptanceLatency = latencies(byAccepted[i])
		r.Stages[i].AckLatency, r.Stages[i].ReceiveLatency = latencies(byAck[i]), latencies(byRecv[i])
	}
	return b.decorate(r)
}

func readBurstMessages(c *loadClient, b *burstMeter, readers *sync.WaitGroup) {
	defer readers.Done()
	defer close(c.done)
	c.conn.SetReadLimit(64 * 1024)
	for {
		kind, data, err := c.conn.ReadMessage()
		if err != nil {
			b.m.disconnected(c.identity.ID, err)
			return
		}
		var frame serverMessage
		if kind != websocket.TextMessage || json.Unmarshal(data, &frame) != nil {
			b.m.mu.Lock()
			b.m.invalidFrames++
			b.m.mu.Unlock()
			continue
		}
		if frame.Type == "error" {
			var payload struct {
				Message string `json:"message"`
			}
			_ = json.Unmarshal(data, &payload)
			category := "other_business_error"
			switch payload.Message {
			case "保存消息失败，请稍后重试":
				category = "server_reported_save_failure"
			case "消息内容不能超过1000个字符", "消息不能为空", "接收用户ID必须大于0":
				category = "validation"
			}
			b.mu.Lock()
			if b.report.BusinessFailureCounts == nil {
				b.report.BusinessFailureCounts = map[string]int{}
			}
			b.report.BusinessFailureCounts[category]++
			b.mu.Unlock()
		}
		event := b.m.observe(c.identity.ID, frame)
		// 协议解析在共享锁外完成；observe已验证身份/内容且只对首次接收产生事件。
		seq := 0
		if event.received {
			rest := strings.TrimPrefix(frame.Content, "burst:"+b.report.RunID+":")
			_, rest, _ = strings.Cut(rest, ":")
			number, _, _ := strings.Cut(rest, ":")
			seq, _ = strconv.Atoi(number)
		}
		b.mu.Lock()
		if meta := b.items[event.content]; meta != nil {
			stage := &b.report.Stages[meta.stage]
			if event.accepted {
				stage.Accepted++
			}
			if event.publishUnknown {
				stage.PublishUnknown++
			}
			if (event.ack || event.businessError) && !meta.slotReleased {
				meta.slotReleased = true
				b.inFlight.Add(-1)
			}
			if event.ack {
				stage.Ack++
				meta.acknowledged = true
				if meta.timedOut {
					stage.LateAck++
				}
			}
			if event.received {
				stage.Received++
			}
			if event.businessError {
				stage.BusinessErrors++
			}
		}
		if event.received {
			if b.lastReceived == nil {
				b.lastReceived = map[int64]int{}
			}
			if seq < b.lastReceived[frame.From] {
				b.report.OutOfOrder++
			}
			b.lastReceived[frame.From] = max(seq, b.lastReceived[frame.From])
		}
		b.mu.Unlock()
	}
}

func (b *burstMeter) point() burstReport {
	started := time.Now()
	r := b.liveSnapshot()
	point := burstPoint{Seconds: time.Since(b.started).Seconds(), Phase: r.Phase, Written: r.Messages.Written,
		Ack: r.Messages.Acknowledged, Received: r.Messages.Received, PendingAck: r.Messages.MissingAck, PendingReceive: r.Messages.MissingReceive,
		Accepted: r.Messages.Accepted, AcceptedPendingSave: r.Messages.AcceptedPendingSave}
	g := b.sampler.sample(r.Phase, time.Since(started))
	b.mu.Lock()
	b.report.Points = append(b.report.Points, point)
	b.report.Generator = append(b.report.Generator, g)
	b.mu.Unlock()
	r.Points = append(r.Points, point)
	r.Generator = append(r.Generator, g)
	return r
}
func (b *burstMeter) complete() bool {
	if b.active.Load() != 0 {
		return false
	}
	r := b.m.progress()
	return r.MissingAck == 0 && r.MissingReceive == 0
}

// 每个发送者最多一个等待所选确认的任务；另以全局在途上限约束已受理但未保存的消息。
type burstSender struct {
	client *loadClient
	busy   atomic.Bool
	jobs   chan int
}

func burstWrite(ctx context.Context, s *burstSender, c burstConfig, b *burstMeter, stage, seq int) bool {
	content := fmt.Sprintf("burst:%s:%d:%d:", b.report.RunID, s.client.identity.ID, seq)
	content += strings.Repeat("x", max(0, c.PayloadBytes-len(content)))
	b.mu.Lock()
	b.items[content] = &burstItem{stage: stage}
	item := b.m.beginStage(content, s.client.identity.ID, s.client.peer, stage)
	b.mu.Unlock()
	err := s.client.conn.SetWriteDeadline(time.Now().Add(time.Duration(c.TimeoutMs) * time.Millisecond))
	if err == nil {
		err = s.client.conn.WriteJSON(map[string]any{"toUserId": s.client.peer, "content": content})
	}
	b.m.writeResult(content, err)
	if err == nil {
		b.mu.Lock()
		b.report.Stages[stage].Written++
		b.mu.Unlock()
	}
	if err != nil {
		b.mu.Lock()
		b.report.Stages[stage].WriteErrors++
		if !b.items[content].slotReleased {
			b.items[content].slotReleased = true
			b.inFlight.Add(-1)
		}
		b.mu.Unlock()
		return false
	}
	timer := time.NewTimer(time.Duration(c.TimeoutMs) * time.Millisecond)
	defer timer.Stop()
	wait := item.done
	if c.WaitFor == "accepted" {
		wait = item.release
	}
	select {
	case <-wait:
		b.m.mu.Lock()
		failed := item.businessError || (c.WaitFor == "accepted" && item.publishUnknown && item.acceptedAt.IsZero() && item.ackAt.IsZero())
		b.m.mu.Unlock()
		b.m.clearPending(s.client.identity.ID, false)
		return !failed
	case <-timer.C:
		b.mu.Lock()
		b.items[content].timedOut = true
		if b.items[content].acknowledged {
			b.report.Stages[stage].LateAck++
		}
		b.report.Stages[stage].AckTimeouts++
		b.mu.Unlock()
		// 保留pending以记录晚到的错误；此连接不再复用，也不重试不确定写入。
		b.m.mu.Lock()
		b.m.ackTimeouts++
		b.m.mu.Unlock()
		return false
	case <-s.client.done:
		return false
	case <-ctx.Done():
		return false
	}
}

func runBurst(ctx context.Context, c burstConfig, api *apiClient, id string, progress func(burstReport)) (result burstReport) {
	planned := 0
	for _, p := range c.Phases {
		planned += p.Rate * p.Seconds
	}
	// 已经有计划上限；准备期预留容量，减少发压期间扩容和GC。
	b := &burstMeter{report: burstReport{RunID: id, Status: "running", Phase: "logging_in", StartedAt: time.Now().UTC().Format(time.RFC3339Nano), Config: c, RecoverySeconds: -1}, items: make(map[string]*burstItem, planned), m: newMeasurementsCapacity(planned), started: time.Now()}
	b.m.totals.ReplayTolerant = c.WaitFor == "accepted"
	for _, p := range c.Phases {
		b.report.Stages = append(b.report.Stages, burstStage{Name: p.Name, Rate: p.Rate, Seconds: p.Seconds, Planned: p.Rate * p.Seconds})
	}
	var clients []*loadClient
	var readers, writers sync.WaitGroup
	workCtx, stop := context.WithCancel(ctx)
	defer stop()
	progressCtx, stopProgress := context.WithCancel(ctx)
	var tickerWG sync.WaitGroup
	tickerWG.Add(1)
	go func() {
		defer tickerWG.Done()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-progressCtx.Done():
				return
			case <-ticker.C:
				r := b.point()
				if progress != nil {
					progress(r)
				}
			}
		}
	}()
	defer func() {
		stop()
		writers.Wait()
		stopProgress()
		tickerWG.Wait()
		b.m.mu.Lock()
		b.m.closing = true
		b.m.mu.Unlock()
		closeConnections := func(_ context.Context, i int) error {
			_ = clients[i].conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(1000, "test finished"), time.Now().Add(100*time.Millisecond))
			return clients[i].conn.Close()
		}
		_ = runSetupWorkers(context.Background(), len(clients), 64, 0, closeConnections)
		readers.Wait()
		if ctx.Err() != nil {
			b.mu.Lock()
			b.report.Status = "stopped"
			b.report.Error = "任务已取消或超过总时限"
			b.mu.Unlock()
		}
		b.point()
		result = b.snapshot()
		// 关闭前最后的读取也可能补充重复、断线等证据，最终报告重新判定。
		if result.Status == "passed" && result.hasFailures() {
			result.Status = "failed"
			result.Messages.Status = "failed"
		}
		if progress != nil {
			progress(result)
		}
	}()
	fail := func(message string) { b.mu.Lock(); b.report.Status = "failed"; b.report.Error = message; b.mu.Unlock() }
	identities := make([]login, c.Users)
	var identityMu sync.Mutex
	seen := map[int64]bool{}
	err := runSetupWorkers(workCtx, c.Users, c.SetupConcurrency, 0, func(jobCtx context.Context, i int) error {
		started := time.Now()
		v, e := api.login(jobCtx, c.UserAPI, account{Phone: fmt.Sprintf("%s%04d", c.Prefix, c.Start+i)})
		if e != nil {
			b.mu.Lock()
			b.report.Failures = append(b.report.Failures, burstFailure("login", i+1, 0, started, e))
			b.mu.Unlock()
			return errors.New("登录失败，未发送消息")
		}
		identityMu.Lock()
		defer identityMu.Unlock()
		if seen[v.ID] {
			return errors.New("账号池包含重复身份")
		}
		seen[v.ID] = true
		identities[i] = v
		return nil
	})
	if err != nil {
		fail(err.Error())
		return
	}
	b.mu.Lock()
	b.report.Phase = "checking_friends"
	b.mu.Unlock()
	o := options{socialAPI: c.SocialAPI}
	err = runSetupWorkers(workCtx, c.Users/2, min(c.SetupConcurrency, 10), 0, func(jobCtx context.Context, i int) error {
		a, z := identities[2*i], identities[2*i+1]
		if c.EnsureFriends {
			return ensureFriendPair(jobCtx, o, api, a, z)
		}
		for _, pair := range [][2]login{{a, z}, {z, a}} {
			ok, e := hasFriend(jobCtx, o, api, pair[0], pair[1].ID)
			if e != nil || !ok {
				return errors.New("配对好友关系未通过检查；请先准备或显式启用建立好友")
			}
		}
		return nil
	})
	if err != nil {
		fail("好友检查或准备失败，未发送消息")
		return
	}
	if c.AuditPages > 0 {
		b.mu.Lock()
		b.report.Phase = "audit_baseline"
		b.mu.Unlock()
		bounds, baselineErr := captureBurstAuditBounds(workCtx, c, api, identities)
		if baselineErr != nil {
			b.mu.Lock()
			b.report.Audit = burstAudit{Enabled: true, Scope: "after-preflight-id", Errors: 1}
			b.mu.Unlock()
			fail("历史核验边界准备失败，未发送消息")
			return
		}
		b.auditBounds = bounds
	}
	b.mu.Lock()
	b.report.Phase = "connecting"
	b.mu.Unlock()
	clientSlots := make([]*loadClient, c.Users)
	err = runSetupWorkers(workCtx, c.Users, c.SetupConcurrency, 5*time.Millisecond, func(jobCtx context.Context, i int) error {
		seconds := c.DrainSeconds + 60
		for _, p := range c.Phases {
			seconds += p.Seconds
		}
		if time.Until(time.Unix(identities[i].Expire, 0)) <= time.Duration(seconds)*time.Second {
			return errors.New("登录有效期不足以覆盖测试")
		}
		// Gorilla只把context直接用于拨号；升级读响应期间也要响应取消。
		var stopDialCancel func() bool
		dial := websocket.Dialer{HandshakeTimeout: time.Duration(c.TimeoutMs) * time.Millisecond, Subprotocols: []string{"baiyun", identities[i].Token}, NetDialContext: func(dialCtx context.Context, network, address string) (net.Conn, error) {
			conn, e := (&net.Dialer{}).DialContext(dialCtx, network, address)
			if e == nil {
				stopDialCancel = context.AfterFunc(jobCtx, func() { _ = conn.Close() })
			}
			return conn, e
		}}
		started := time.Now()
		conn, response, e := dial.DialContext(jobCtx, c.WS, http.Header{"Origin": []string{c.Origin}})
		if stopDialCancel != nil {
			stopDialCancel()
		}
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		if e != nil {
			b.mu.Lock()
			b.report.Failures = append(b.report.Failures, burstFailure("handshake", i+1, identities[i].ID, started, e))
			b.mu.Unlock()
			return errors.New("WS握手失败，未发送消息")
		}
		if conn.Subprotocol() != "baiyun" {
			conn.Close()
			return errors.New("WS子协议不符")
		}
		clientSlots[i] = &loadClient{identity: identities[i], peer: identities[i^1].ID, conn: conn, done: make(chan struct{})}
		return nil
	})
	for _, client := range clientSlots {
		if client != nil {
			clients = append(clients, client)
		}
	}
	b.mu.Lock()
	b.report.Connected = len(clients)
	b.mu.Unlock()
	if err != nil {
		fail(err.Error())
		return
	}
	for _, client := range clients {
		readers.Add(1)
		go readBurstMessages(client, b, &readers)
	}
	senders := make([]*burstSender, len(clients))
	for i, client := range clients {
		s := &burstSender{client: client, jobs: make(chan int, 1)}
		senders[i] = s
		writers.Add(1)
		go func() {
			defer writers.Done()
			seq := 0
			for {
				select {
				case <-workCtx.Done():
					return
				case stage := <-s.jobs:
					if workCtx.Err() != nil {
						b.active.Add(-1)
						b.inFlight.Add(-1)
						return
					}
					seq++
					ok := burstWrite(workCtx, s, c, b, stage, seq)
					b.active.Add(-1)
					if !ok {
						return
					}
					s.busy.Store(false)
				}
			}
		}()
	}
	cursor := 0
	for stage, p := range c.Phases {
		if ctx.Err() != nil {
			return
		}
		started := time.Now()
		b.mu.Lock()
		b.report.Phase = p.Name
		b.report.Stages[stage].StartedAt = started.UTC().Format(time.RFC3339Nano)
		b.mu.Unlock()
		total := p.Rate * p.Seconds
		for n := 0; n < total; n++ {
			due := started.Add(time.Duration(float64(n) / float64(p.Rate) * float64(time.Second)))
			if !waitDuration(workCtx, time.Until(due)) {
				return
			}
			b.mu.Lock()
			b.report.Stages[stage].Offered++
			lag := time.Since(due)
			b.report.Stages[stage].MaxScheduleLagMs = max(b.report.Stages[stage].MaxScheduleLagMs, float64(lag)/float64(time.Millisecond))
			b.mu.Unlock()
			// 压测机落后超过100ms的时隙直接标记，不集中补发造成伪造的流量尖峰。
			if lag > 100*time.Millisecond {
				b.mu.Lock()
				b.report.Stages[stage].GeneratorLate++
				b.mu.Unlock()
				continue
			}
			limit := c.MaxInFlight
			if limit == 0 {
				limit = c.Users
			}
			if (c.WaitFor == "accepted" || c.MaxInFlight > 0) && b.inFlight.Load() >= int64(limit) {
				b.mu.Lock()
				b.report.Stages[stage].InFlightLimited++
				b.mu.Unlock()
				continue
			}
			dispatched := false
			for tries := 0; tries < len(senders); tries++ {
				s := senders[cursor%len(senders)]
				cursor++
				if s.busy.CompareAndSwap(false, true) {
					b.active.Add(1)
					inFlight := b.inFlight.Add(1)
					b.mu.Lock()
					b.report.PeakInFlight = max(b.report.PeakInFlight, inFlight)
					b.mu.Unlock()
					select {
					case s.jobs <- stage:
						dispatched = true
					case <-workCtx.Done():
						b.active.Add(-1)
						b.inFlight.Add(-1)
						return
					}
					break
				}
			}
			if !dispatched {
				b.mu.Lock()
				b.report.Stages[stage].Busy++
				b.mu.Unlock()
			}
		}
		if !waitDuration(workCtx, time.Until(started.Add(time.Duration(p.Seconds)*time.Second))) {
			return
		}
		b.mu.Lock()
		b.report.Stages[stage].Elapsed = time.Since(started).Seconds()
		b.mu.Unlock()
	}
	b.mu.Lock()
	b.report.Phase = "draining"
	b.mu.Unlock()
	drainedAt := time.Now()
	for time.Since(drainedAt) < time.Duration(c.DrainSeconds)*time.Second {
		if b.complete() {
			b.mu.Lock()
			b.report.RecoverySeconds = time.Since(drainedAt).Seconds()
			b.mu.Unlock()
			break
		}
		if !waitDuration(ctx, 50*time.Millisecond) {
			return
		}
	}
	// 先结束所有发送任务，再做历史只读核验；保留连接读取以观察晚到消息。
	stop()
	writers.Wait()
	if c.AuditPages > 0 && ctx.Err() == nil {
		b.mu.Lock()
		b.report.Phase = "auditing"
		b.mu.Unlock()
		audit := auditBurst(ctx, c, api, identities, b)
		b.mu.Lock()
		b.report.Audit = audit
		b.mu.Unlock()
	}
	r := b.liveSnapshot()
	status := "passed"
	if r.hasFailures() {
		status = "failed"
	}
	b.mu.Lock()
	b.report.Status = status
	b.report.Phase = "finished"
	b.mu.Unlock()
	return
}
