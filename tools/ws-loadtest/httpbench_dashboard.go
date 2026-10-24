package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

// 复用dashboard的本机来源、Host和随机控制密钥检查；HTTP/WS任务互斥。
func (d *dashboard) serveHTTPBench(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "GET" && r.URL.Path == "/ws-loadtest-control/http/status":
		d.mu.Lock()
		state := d.httpState
		state.AccountModes = []string{"single", "multi"}
		d.mu.Unlock()
		dashboardJSON(w, 200, state)
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/http/stop":
		var request struct {
			RunID string `json:"runId"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
			dashboardJSON(w, 400, map[string]string{"message": "任务ID无效"})
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if request.RunID == "" || request.RunID != d.httpState.RunID {
			dashboardJSON(w, 409, map[string]string{"message": "任务已变化，请刷新"})
			return
		}
		if d.httpCancel != nil && d.httpState.Running {
			d.httpCancel()
		}
		dashboardJSON(w, 200, map[string]bool{"stopping": true})
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/http/start":
		var request httpBenchRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			dashboardJSON(w, 400, map[string]string{"message": "请求格式无效"})
			return
		}
		if err := validateHTTPBench(request); err != nil {
			dashboardJSON(w, 400, map[string]string{"message": err.Error()})
			return
		}
		request.Server = strings.TrimRight(request.Server, "/")
		if request.AccountMode == "" {
			request.AccountMode = "single"
		}
		request.AccountCount = 1
		if request.AccountMode == "multi" {
			request.AccountCount = len(request.Accounts)
		}
		d.mu.Lock()
		if d.state.Running || d.httpState.Running || d.burstState.Running {
			d.mu.Unlock()
			dashboardJSON(w, 409, map[string]string{"message": "已有HTTP或WS任务运行，请先停止"})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		id := newRunID()
		settings := request.httpBenchSettings
		settings.Levels = append([]int(nil), settings.Levels...)
		d.httpState = httpBenchState{Running: true, RunID: id, Stage: "logging_in", Settings: &settings, Results: []httpBenchStage{}}
		d.httpCancel = cancel
		d.wg.Add(1)
		d.mu.Unlock()
		go d.executeHTTPBench(ctx, cancel, request, id)
		dashboardJSON(w, 202, map[string]string{"runId": id})
	default:
		dashboardJSON(w, 404, map[string]string{"message": "请更新本机压测引擎"})
	}
}

func (d *dashboard) executeHTTPBench(ctx context.Context, cancel context.CancelFunc, request httpBenchRequest, id string) {
	defer d.wg.Done()
	defer cancel()
	tokens, err := loginHTTPAccounts(ctx, request, func(value httpLoginProgress) {
		d.mu.Lock()
		d.httpState.Login = &value
		d.mu.Unlock()
	})
	request.Password = ""
	request.Phone = ""
	request.Accounts = nil
	finish := func(stage, message string) {
		d.mu.Lock()
		d.httpState.Running = false
		d.httpState.Stage = stage
		d.httpState.Error = message
		d.httpCancel = nil
		state := d.httpState
		d.mu.Unlock()
		if writeJSON(filepath.Join("tools", "ws-loadtest", "results", "http-"+id+".json"), state) != nil {
			d.mu.Lock()
			if d.httpState.RunID == id {
				d.httpState.Error = "报告保存失败，请使用页面导出"
			}
			d.mu.Unlock()
		}
	}
	if err != nil {
		stage := "failed"
		if ctx.Err() != nil {
			stage = "stopped"
		}
		message := err.Error()
		if ctx.Err() != nil {
			message = "登录已停止或达到任务时限；未开始查询压测"
		}
		finish(stage, message)
		return
	}
	for _, level := range request.Levels {
		if ctx.Err() != nil {
			break
		}
		d.mu.Lock()
		d.httpState.Stage = "running"
		d.httpState.Current = nil
		d.mu.Unlock()
		result := runHTTPStageTokens(context.WithValue(ctx, httpBenchRunKey{}, id), request.httpBenchSettings, level, tokens, func(s httpBenchStage) { d.mu.Lock(); d.httpState.Current = &s; d.mu.Unlock() })
		d.mu.Lock()
		d.httpState.Results = append(append([]httpBenchStage(nil), d.httpState.Results...), result)
		d.httpState.Current = nil
		d.mu.Unlock()
		if result.State == "unauthorized" {
			finish("unauthorized", "登录失效，停止后续档位")
			return
		}
	}
	if ctx.Err() != nil {
		finish("stopped", "")
		return
	}
	finish("completed", "")
}
