package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// 在线模式只完成登录、握手和持续读取（自动响应Ping），不发送业务消息。
func runConnections(ctx context.Context, o options, api *apiClient, entries []account, batch string) (report loadReport, runErr error) {
	started := time.Now()
	var mu sync.Mutex
	var clients []*websocket.Conn
	var readers sync.WaitGroup
	var handshakes []float64
	var earliestExpiry int64
	var holdStarted, loginStarted, connectStarted time.Time
	holdSeconds := 0.0
	closing := false
	status := "setup_failed"
	metrics := loadReport{RunID: batch, Topology: "connections", Users: o.users, ExpectedConnections: o.users,
		SetupDiagnosticsVersion: 1, RequestedHoldSeconds: o.duration.Seconds(), Status: "logging_in",
		LoginConcurrency: max(1, o.loginConcurrency), ConnectConcurrency: max(1, o.connectConcurrency), RampMs: float64(o.ramp) / float64(time.Millisecond)}
	snapshot := func() loadReport {
		mu.Lock()
		defer mu.Unlock()
		value := metrics
		value.SetupFailures = append([]setupFailure(nil), metrics.SetupFailures...)
		value.SetupFailureCounts = make(map[string]int, len(metrics.SetupFailureCounts))
		for key, count := range metrics.SetupFailureCounts {
			value.SetupFailureCounts[key] = count
		}
		value.DisconnectDetails = append([]disconnectDetail(nil), metrics.DisconnectDetails...)
		value.ElapsedSeconds = time.Since(started).Seconds()
		value.HandshakeLatency = latencies(append([]float64(nil), handshakes...))
		value.HoldSeconds = holdSeconds
		if !closing && metrics.Status == "logging_in" && !loginStarted.IsZero() {
			value.LoginSeconds = time.Since(loginStarted).Seconds()
		}
		if !closing && metrics.Status == "connecting" && !connectStarted.IsZero() {
			value.ConnectionSetupSeconds = time.Since(connectStarted).Seconds()
		}
		if !holdStarted.IsZero() && !closing {
			value.HoldSeconds = time.Since(holdStarted).Seconds()
		}
		return value
	}
	progressDone := make(chan struct{})
	var progress sync.WaitGroup
	if o.loadProgress != nil {
		progress.Add(1)
		go func() {
			defer progress.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-progressDone:
					return
				case <-ticker.C:
					o.loadProgress(snapshot())
				}
			}
		}()
	}
	defer func() {
		close(progressDone)
		progress.Wait()
		mu.Lock()
		closing = true
		metrics.OnlineAtEnd = metrics.ActiveConnections
		if !holdStarted.IsZero() {
			holdSeconds = time.Since(holdStarted).Seconds()
		}
		mu.Unlock()
		// 清理同样有界；共用截止时间，避免大量失效连接串行等待200ms。
		deadline := time.Now().Add(200 * time.Millisecond)
		_ = runSetupWorkers(context.Background(), len(clients), 64, 0, func(_ context.Context, i int) error {
			_ = clients[i].WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "connection test finished"), deadline)
			_ = clients[i].Close()
			return nil
		})
		readers.Wait()
		report = snapshot()
		report.Status = status
		if ctx.Err() != nil {
			report.Status, runErr = "interrupted", errors.New("在线连接测试已取消")
		}
	}()
	identities := make([]login, len(entries))
	seen := make(map[int64]int)
	loginInFlight, loginDone := 0, 0
	mu.Lock()
	loginStarted = time.Now()
	mu.Unlock()
	err := runSetupWorkers(ctx, len(entries), metrics.LoginConcurrency, 0, func(workCtx context.Context, i int) error {
		mu.Lock()
		metrics.LoginAttempts++
		loginInFlight++
		metrics.PeakLoginInFlight = max(metrics.PeakLoginInFlight, loginInFlight)
		mu.Unlock()
		begin := time.Now()
		identity, err := api.login(workCtx, o.userAPI, entries[i])
		mu.Lock()
		defer mu.Unlock()
		loginInFlight--
		loginDone++
		if o.preparationProgress != nil {
			o.preparationProgress("登录测试账号", loginDone, len(entries))
		}
		if workCtx.Err() != nil {
			metrics.CancelledLogins++
			return workCtx.Err()
		}
		if err != nil {
			metrics.LoginFailures++
			recordSetupFailure(&metrics, "login", i, entries[i].ID, time.Since(begin), err, 0, "http_response")
			return nil
		}
		if seen[identity.ID] > 0 {
			return errors.New("不同测试账号登录到相同用户")
		}
		seen[identity.ID] = i + 1
		identities[i] = identity
		metrics.LoginSucceeded++
		return nil
	})
	mu.Lock()
	metrics.LoginSeconds = time.Since(loginStarted).Seconds()
	mu.Unlock()
	if err != nil {
		return report, err
	}
	successful := identities[:0]
	for _, identity := range identities {
		if identity.ID > 0 {
			successful = append(successful, identity)
		}
	}
	identities = successful
	mu.Lock()
	metrics.Status = "connecting"
	connectStarted = time.Now()
	mu.Unlock()
	handshakeInFlight, connectDone := 0, 0
	err = runSetupWorkers(ctx, len(identities), metrics.ConnectConcurrency, o.ramp, func(workCtx context.Context, i int) error {
		identity := identities[i]
		// 发起时检查握手/保持及剩余间隔预算；全部完成后再检查最早到期令牌。
		// 不用“人数×最大超时”拒绝本可快速完成的串行对照。
		remaining := o.duration + o.timeout + time.Duration(len(identities)-i-1)*o.ramp
		if time.Until(time.Unix(identity.Expire, 0)) <= remaining {
			return errors.New("令牌有效期不足以覆盖建连与保持时间")
		}
		mu.Lock()
		metrics.ConnectionAttempts++
		handshakeInFlight++
		metrics.PeakHandshakeInFlight = max(metrics.PeakHandshakeInFlight, handshakeInFlight)
		mu.Unlock()
		begin := time.Now()
		dialer := websocket.Dialer{HandshakeTimeout: o.timeout, Subprotocols: []string{"baiyun", identity.Token}}
		// TCP已建立但HTTP握手未返回时，主动停止也应关闭底层连接，避免等满握手超时。
		var stopCancel func() bool
		phase := "tcp_connect"
		dialer.NetDialContext = func(dialCtx context.Context, network, address string) (net.Conn, error) {
			wire, err := (&net.Dialer{}).DialContext(dialCtx, network, address)
			if err == nil {
				phase = "http_upgrade"
				if strings.HasPrefix(o.wsURL, "wss:") {
					phase = "tls_or_http_upgrade"
				}
				stopCancel = context.AfterFunc(workCtx, func() { _ = wire.Close() })
			}
			return wire, err
		}
		conn, response, err := dialer.DialContext(workCtx, o.wsURL, http.Header{"Origin": []string{o.origin}})
		if stopCancel != nil {
			stopCancel()
		}
		if response != nil && response.Body != nil {
			_ = response.Body.Close()
		}
		mu.Lock()
		handshakeInFlight--
		connectDone++
		if o.preparationProgress != nil {
			o.preparationProgress("建立连接", connectDone, len(identities))
		}
		if workCtx.Err() != nil {
			metrics.CancelledConnectionAttempts++
			mu.Unlock()
			if conn != nil {
				_ = conn.Close()
			}
			return workCtx.Err()
		}
		handshakes = append(handshakes, float64(time.Since(begin))/float64(time.Millisecond))
		if err != nil || conn == nil || conn.Subprotocol() != "baiyun" {
			metrics.ConnectionFailures++
			statusCode := 0
			if response != nil {
				statusCode = response.StatusCode
			}
			recordSetupFailure(&metrics, "handshake", seen[identity.ID]-1, identity.ID, time.Since(begin), err, statusCode, phase)
			mu.Unlock()
			if conn != nil {
				_ = conn.Close()
			}
			return nil
		}
		clients = append(clients, conn)
		if earliestExpiry == 0 || identity.Expire < earliestExpiry {
			earliestExpiry = identity.Expire
		}
		metrics.Connected++
		metrics.ActiveConnections++
		metrics.PeakConnections = max(metrics.PeakConnections, metrics.ActiveConnections)
		readers.Add(1)
		mu.Unlock()
		go func(conn *websocket.Conn, userID int64) {
			defer readers.Done()
			conn.SetReadLimit(64 * 1024)
			for {
				_, _, err := conn.ReadMessage()
				mu.Lock()
				if err != nil {
					metrics.ActiveConnections--
					if !closing && ctx.Err() == nil {
						metrics.Disconnects++
						metrics.DisconnectDetails = appendDisconnect(metrics.DisconnectDetails, &metrics.DisconnectDetailsOmitted, userID, err)
					}
					mu.Unlock()
					return
				}
				metrics.IncomingMessages++
				mu.Unlock()
			}
		}(conn, identity.ID)
		return nil
	})
	mu.Lock()
	metrics.ConnectionSetupSeconds = time.Since(connectStarted).Seconds()
	mu.Unlock()
	if err != nil {
		return report, err
	}
	if snapshot().ActiveConnections == 0 {
		status = "failed"
		return report, errors.New("没有可保持的在线连接，请检查登录、WS来源和服务器状态")
	}
	if time.Until(time.Unix(earliestExpiry, 0)) <= o.duration {
		status = "failed"
		return report, errors.New("建连完成时令牌有效期不足以覆盖保持时间")
	}
	mu.Lock()
	metrics.Status, holdStarted = "holding", time.Now()
	mu.Unlock()
	if !waitDuration(ctx, o.duration) {
		return report, ctx.Err()
	}
	result := snapshot()
	status = "passed"
	if result.ConnectionFailures+result.LoginFailures+result.Disconnects > 0 || result.Connected != o.users || result.ActiveConnections != o.users {
		status = "failed"
		return report, errors.New("存在登录失败、握手失败或异常断线，请查看连接报告")
	}
	return report, nil
}
