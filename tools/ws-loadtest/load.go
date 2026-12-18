package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

type loadClient struct {
	identity login
	peer     int64
	conn     *websocket.Conn
	done     chan struct{}
}

func readMessages(c *loadClient, m *measurements, readers *sync.WaitGroup) {
	defer readers.Done()
	defer close(c.done)
	c.conn.SetReadLimit(64 * 1024)
	for {
		kind, data, err := c.conn.ReadMessage()
		if err != nil {
			m.disconnected(c.identity.ID, err)
			return
		}
		var frame serverMessage
		if kind != websocket.TextMessage || json.Unmarshal(data, &frame) != nil {
			m.mu.Lock()
			m.invalidFrames++
			m.mu.Unlock()
			continue
		}
		m.observe(c.identity.ID, frame)
	}
}

// 每条连接只有此任务写业务消息；读取任务独立运行，自动处理Ping/Pong心跳。
// 当前协议没有请求ID，同一连接最多一条等待确认，不自动重试不确定的发送。
func sendMessages(parent, window context.Context, c *loadClient, o options, batch string, m *measurements, writers *sync.WaitGroup) {
	defer writers.Done()
	ticker := time.NewTicker(o.interval)
	defer ticker.Stop()
	for sequence := 1; ; sequence++ {
		if window.Err() != nil || parent.Err() != nil {
			return
		}
		select {
		case <-c.done:
			return
		default:
		}
		content := fmt.Sprintf("loadtest:%s:%d:%d", batch, c.identity.ID, sequence)
		item := m.begin(content, c.identity.ID, c.peer)
		err := c.conn.SetWriteDeadline(time.Now().Add(o.timeout))
		if err == nil {
			err = c.conn.WriteJSON(map[string]any{"toUserId": c.peer, "content": content})
		}
		m.writeResult(content, err)
		if err != nil {
			m.clearPending(c.identity.ID, false)
			return
		}
		timer := time.NewTimer(o.timeout)
		select {
		case <-item.done:
			timer.Stop()
			m.clearPending(c.identity.ID, false)
			// done关闭与读取循环的修改构成同步，再通过锁读取业务错误状态。
			m.mu.Lock()
			failed := item.businessError
			m.mu.Unlock()
			if failed {
				return
			}
		case <-timer.C:
			m.clearPending(c.identity.ID, true)
			return
		case <-c.done:
			timer.Stop()
			m.clearPending(c.identity.ID, false)
			return
		case <-parent.Done():
			timer.Stop()
			m.clearPending(c.identity.ID, false)
			return
		}
		select {
		case <-window.Done():
			return
		case <-parent.Done():
			return
		case <-c.done:
			return
		case <-ticker.C:
		}
	}
}

func waitDuration(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func runLoad(ctx context.Context, o options, api *apiClient, entries []account, batch string) (report loadReport, runErr error) {
	if o.connectionsOnly {
		return runConnections(ctx, o, api, entries, batch)
	}
	m := newMeasurements()
	started := time.Now()
	var sendStarted time.Time
	var sendSeconds float64
	var clients []*loadClient
	var readers sync.WaitGroup
	status := "setup_failed"
	// 实时快照的元数据用原子变量，避免与连接准备/发送任务产生数据竞争。
	var connected atomic.Int64
	var sendingSince atomic.Int64
	var phase atomic.Value
	phase.Store("connecting")
	progressDone := make(chan struct{})
	var progressWorker sync.WaitGroup
	if o.loadProgress != nil {
		progressWorker.Add(1)
		go func() {
			defer progressWorker.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-progressDone:
					return
				case <-ticker.C:
					r := m.snapshot()
					r.RunID, r.Status, r.Users, r.Connected = batch, phase.Load().(string), o.users, int(connected.Load())
					r.ExpectedConnections, r.Topology = o.users, "pairs"
					if o.targetID > 0 {
						r.ExpectedConnections, r.Topology, r.TargetUserID = o.users+1, "hub", o.targetID
					}
					r.ElapsedSeconds = time.Since(started).Seconds()
					r.TargetMessagesPerSecond = float64(o.users) / o.interval.Seconds()
					if since := sendingSince.Load(); since > 0 {
						r.SendWindowSeconds = math.Min(time.Since(time.Unix(0, since)).Seconds(), o.duration.Seconds())
						if r.SendWindowSeconds > 0 {
							r.ActualWritesPerSecond = float64(r.Written) / r.SendWindowSeconds
						}
					}
					o.loadProgress(r)
				}
			}
		}()
	}
	defer func() {
		close(progressDone)
		progressWorker.Wait()
		m.mu.Lock()
		m.closing = true
		m.mu.Unlock()
		// 并行正常关闭，避免100个关闭超时串行叠加。Close解除读取阻塞。
		var closers sync.WaitGroup
		for _, c := range clients {
			closers.Add(1)
			go func(c *loadClient) {
				defer closers.Done()
				_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "test finished"), time.Now().Add(200*time.Millisecond))
				_ = c.conn.Close()
			}(c)
		}
		closers.Wait()
		readers.Wait()
		report = m.snapshot()
		report.RunID, report.Status, report.Users, report.Connected = batch, status, o.users, len(clients)
		report.Topology, report.ExpectedConnections = "pairs", o.users
		if o.targetID > 0 {
			report.Topology, report.TargetUserID, report.ExpectedConnections = "hub", o.targetID, o.users+1
		}
		report.TargetMessagesPerSecond = float64(o.users) / o.interval.Seconds()
		report.PlannedMaxMessages = o.users * int(math.Ceil(float64(o.duration)/float64(o.interval)))
		report.SendWindowSeconds, report.ElapsedSeconds = sendSeconds, time.Since(started).Seconds()
		if sendSeconds > 0 {
			report.ActualWritesPerSecond = float64(report.Written) / sendSeconds
		}
		if report.Status == "passed" && report.hasFailures() {
			report.Status = "failed"
			runErr = errors.New("存在发送、接收、协议或连接异常，请查看JSON报告计数")
		}
		if ctx.Err() != nil {
			report.Status = "interrupted"
			runErr = errors.New("测试已取消")
		}
	}()
	identities := make([]login, len(entries))
	seen := make(map[int64]bool)
	var target login
	if o.targetID > 0 {
		var err error
		target, err = api.targetLogin(ctx, o)
		if err != nil {
			return report, err
		}
		seen[target.ID] = true
	}
	for i, entry := range entries {
		identity, err := api.login(ctx, o.userAPI, entry)
		if err != nil {
			return report, fmt.Errorf("账号%d登录失败：%w", i+1, err)
		}
		if seen[identity.ID] {
			return report, errors.New("不同清单项登录到相同用户，不能当作独立用户压测")
		}
		seen[identity.ID] = true
		identities[i] = identity
	}
	// 目标连接先建立并持续读取，用于确认100个发送者的消息确实抵达。
	if o.targetID > 0 {
		identities = append([]login{target}, identities...)
	}
	for i, identity := range identities {
		remaining := o.duration + o.drain + o.timeout + time.Duration(len(identities)-i)*o.ramp
		if time.Until(time.Unix(identity.Expire, 0)) <= remaining {
			return report, errors.New("令牌有效期不足以覆盖本次压测，请缩短时长或调整测试环境有效期")
		}
		dialer := websocket.Dialer{HandshakeTimeout: o.timeout, Subprotocols: []string{"baiyun", identity.Token}}
		conn, resp, err := dialer.DialContext(ctx, o.wsURL, http.Header{"Origin": []string{o.origin}})
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		if err != nil {
			return report, fmt.Errorf("账号%d WS握手失败，请检查服务、Origin与登录状态", i+1)
		}
		if conn.Subprotocol() != "baiyun" {
			conn.Close()
			return report, errors.New("服务器未协商baiyun子协议")
		}
		var peerID int64
		if o.targetID == 0 {
			peerID = identities[i^1].ID
		} else if identity.ID != o.targetID {
			peerID = o.targetID
		}
		c := &loadClient{identity: identity, peer: peerID, conn: conn, done: make(chan struct{})}
		clients = append(clients, c)
		connected.Store(int64(len(clients)))
		readers.Add(1)
		go readMessages(c, m, &readers)
		if i+1 < len(identities) && !waitDuration(ctx, o.ramp) {
			return report, errors.New("连接准备已取消")
		}
	}
	for _, c := range clients {
		select {
		case <-c.done:
			return report, errors.New("开始发送前已有连接断开")
		default:
		}
	}
	if o.targetID > 0 {
		fmt.Printf("已连接%d条WS；%d个测试用户向用户%d发送，间隔%s，发送窗口%s\n", len(clients), o.users, o.targetID, o.interval, o.duration)
	} else {
		fmt.Printf("已连接%d个独立用户；开始互发，间隔%s，发送窗口%s\n", len(clients), o.interval, o.duration)
	}
	sendStarted = time.Now()
	sendingSince.Store(sendStarted.UnixNano())
	phase.Store("running")
	window, stopWindow := context.WithTimeout(ctx, o.duration)
	defer stopWindow()
	var writers sync.WaitGroup
	for _, c := range clients {
		if c.peer == 0 {
			continue
		} // 集中接收的目标用户仅接收，不自动替用户回复。
		writers.Add(1)
		go sendMessages(ctx, window, c, o, batch, m, &writers)
	}
	writers.Wait()
	sendSeconds = math.Min(time.Since(sendStarted).Seconds(), o.duration.Seconds())
	phase.Store("draining")
	// 停止新发送后，保留读取任务等待在途消息。低负载时一旦收齐立即结束。
	drain, stopDrain := context.WithTimeout(ctx, o.drain)
	defer stopDrain()
	for !m.complete() && drain.Err() == nil {
		select {
		case <-m.changed:
		case <-drain.Done():
		}
	}
	r := m.snapshot()
	status = "passed"
	if r.hasFailures() {
		status = "failed"
		return report, errors.New("存在发送、接收、协议或连接异常，请查看JSON报告计数")
	}
	return report, nil
}
