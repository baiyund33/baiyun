package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBurstControlValidationAndMutualExclusion(t *testing.T) {
	_, c, _ := newBurstMock(t)
	request := burstRequest{burstConfig: c, Password: "Test-password", ConfirmData: true}
	d, err := newDashboard()
	if err != nil {
		t.Fatal(err)
	}
	if w := controlRequest(d, "GET", "burst/status", nil, ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := controlRequest(d, "GET", "burst/status", nil, d.key); w.Code != 200 || !strings.Contains(w.Body.String(), `"supported":true`) {
		t.Fatal(w.Body.String())
	}
	request.ConfirmData = false
	if w := controlRequest(d, "POST", "burst/start", request, d.key); w.Code != 400 {
		t.Fatal(w.Code)
	}
	request.ConfirmData = true
	d.httpState.Running = true
	if w := controlRequest(d, "POST", "burst/start", request, d.key); w.Code != 409 {
		t.Fatal(w.Code)
	}
	d.httpState.Running = false
	d.burstState.Running = true
	if w := controlRequest(d, "POST", "burst/start", request, d.key); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := controlRequest(d, "POST", "start", validDashboardRequest("https://example.test"), d.key); w.Code != 409 {
		t.Fatal(w.Code)
	}
	if w := controlRequest(d, "POST", "burst/stop", map[string]string{"runId": "wrong"}, d.key); w.Code != 409 {
		t.Fatal(w.Code)
	}
	// 仅验证受保护控制层，不在此触发真实或后台压测。
	body, _ := json.Marshal(d.burstState)
	if strings.Contains(string(body), "Test-password") {
		t.Fatal("password persisted")
	}
}
