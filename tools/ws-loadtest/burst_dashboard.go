package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"time"
)

func (d *dashboard) serveBurst(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == "GET" && r.URL.Path == "/ws-loadtest-control/burst/status":
		d.mu.Lock()
		s := d.burstState
		s.Supported = true
		s.KafkaSupported = true
		d.mu.Unlock()
		dashboardJSON(w, 200, s)
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/burst/stop":
		var request struct {
			RunID string `json:"runId"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&request) != nil {
			dashboardJSON(w, 400, map[string]string{"message": "任务ID无效"})
			return
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		if request.RunID == "" || request.RunID != d.burstState.RunID {
			dashboardJSON(w, 409, map[string]string{"message": "任务已变化"})
			return
		}
		if d.burstCancel != nil {
			d.burstCancel()
		}
		dashboardJSON(w, 200, map[string]bool{"stopping": true})
	case r.Method == "POST" && r.URL.Path == "/ws-loadtest-control/burst/start":
		var request burstRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF {
			dashboardJSON(w, 400, map[string]string{"message": "配置格式无效"})
			return
		}
		if err := validateBurst(request.burstConfig); err != nil {
			dashboardJSON(w, 400, map[string]string{"message": err.Error()})
			return
		}
		if !request.ConfirmData {
			dashboardJSON(w, 400, map[string]string{"message": "请确认测试将真实保存消息"})
			return
		}
		if _, err := passwordWithLookup(account{}, func(string) string { return request.Password }); err != nil {
			dashboardJSON(w, 400, map[string]string{"message": err.Error()})
			return
		}
		d.mu.Lock()
		if d.state.Running || d.httpState.Running || d.burstState.Running {
			d.mu.Unlock()
			dashboardJSON(w, 409, map[string]string{"message": "已有压测运行，请先停止"})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		id := newRunID()
		d.burstState = burstState{Running: true, RunID: id, Supported: true, KafkaSupported: true}
		d.burstCancel = cancel
		d.wg.Add(1)
		d.mu.Unlock()
		go func() {
			defer d.wg.Done()
			defer cancel()
			api := newAPI(time.Duration(request.TimeoutMs) * time.Millisecond)
			defer api.client.CloseIdleConnections()
			api.credentials = map[string]string{passwordEnvironment: request.Password}
			request.Password = ""
			report := runBurst(ctx, request.burstConfig, api, id, func(r burstReport) { d.mu.Lock(); d.burstState.Report = &r; d.mu.Unlock() })
			api.credentials = nil
			if writeJSON(filepath.Join("tools", "ws-loadtest", "results", "burst-"+id+".json"), report) != nil {
				report.Status = "failed"
				report.Error = "报告保存失败，请从页面导出"
			}
			d.mu.Lock()
			d.burstState.Report = &report
			d.burstState.Running = false
			d.burstCancel = nil
			d.mu.Unlock()
		}()
		dashboardJSON(w, 202, map[string]string{"runId": id})
	default:
		dashboardJSON(w, 404, map[string]string{"message": "接口不存在"})
	}
}
