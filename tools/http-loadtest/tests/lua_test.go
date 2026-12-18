package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/yuin/gopher-lua"
)

// 执行真实Lua脚本，模拟wrk各线程独立解释器和setup/get/set/format接口。
// 只使用临时假令牌，不依赖本机安装wrk，也不访问网络。
func TestWrkLuaRoundRobinReportAnd401(t *testing.T) {
	for _, tc := range []struct {
		name              string
		accounts, workers int
	}{
		{"even-pool", 100, 2}, {"coprime-pool", 5, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			folder := t.TempDir()
			tokenFile, reportFile := filepath.Join(folder, "tokens"), filepath.Join(folder, "stage.json")
			var tokens []string
			for i := 0; i < tc.accounts; i++ {
				tokens = append(tokens, "fake-token-"+string(rune('A'+i)))
			}
			if err := os.WriteFile(tokenFile, []byte(strings.Join(tokens, "\n")+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("BAIYUN_HTTP_TOKEN_FILE", tokenFile)
			t.Setenv("BAIYUN_HTTP_STAGE_REPORT", reportFile)
			t.Setenv("BAIYUN_HTTP_THREADS", string(rune('0'+tc.workers)))
			script := filepath.Join("..", "multi-account.lua")
			parent := lua.NewState()
			defer parent.Close()
			if err := parent.DoFile(script); err != nil {
				t.Fatal(err)
			}
			var states []*lua.LState
			for index := 0; index < tc.workers; index++ {
				worker := lua.NewState()
				defer worker.Close()
				if err := worker.DoFile(script); err != nil {
					t.Fatal(err)
				}
				wrk := worker.NewTable()
				wrk.RawSetString("format", worker.NewFunction(func(l *lua.LState) int {
					headers := l.CheckTable(3)
					l.Push(headers.RawGetString("Authorization"))
					return 1
				}))
				thread := worker.NewTable()
				thread.RawSetString("stop", worker.NewFunction(func(l *lua.LState) int { l.SetGlobal("stopped", lua.LTrue); return 0 }))
				wrk.RawSetString("thread", thread)
				worker.SetGlobal("wrk", wrk)
				proxy := parent.NewTable()
				proxy.RawSetString("set", parent.NewFunction(func(l *lua.LState) int {
					worker.SetGlobal(l.CheckString(2), l.Get(3))
					return 0
				}))
				proxy.RawSetString("get", parent.NewFunction(func(l *lua.LState) int {
					l.Push(worker.GetGlobal(l.CheckString(2)))
					return 1
				}))
				if err := parent.CallByParam(lua.P{Fn: parent.GetGlobal("setup"), NRet: 0, Protect: true}, proxy); err != nil {
					t.Fatal(err)
				}
				if err := worker.CallByParam(lua.P{Fn: worker.GetGlobal("init"), NRet: 0, Protect: true}, worker.NewTable()); err != nil {
					t.Fatal(err)
				}
				states = append(states, worker)
			}
			seen := map[string]bool{}
			for _, worker := range states {
				for i := 0; i < tc.accounts; i++ {
					if err := worker.CallByParam(lua.P{Fn: worker.GetGlobal("request"), NRet: 1, Protect: true}); err != nil {
						t.Fatal(err)
					}
					header := worker.Get(-1).String()
					worker.Pop(1)
					seen[header] = true
					if !strings.HasPrefix(header, "Bearer fake-token-") {
						t.Fatal("identity missing")
					}
					if err := worker.CallByParam(lua.P{Fn: worker.GetGlobal("response"), NRet: 0, Protect: true}, lua.LNumber(200), worker.NewTable(), lua.LString("{}")); err != nil {
						t.Fatal(err)
					}
				}
			}
			if len(seen) != tc.accounts {
				t.Fatalf("pool not fully covered: %d", len(seen))
			}
			if err := states[0].CallByParam(lua.P{Fn: states[0].GetGlobal("response"), NRet: 0, Protect: true}, lua.LNumber(401), states[0].NewTable(), lua.LString("ignored")); err != nil {
				t.Fatal(err)
			}
			if states[0].GetGlobal("stopped") != lua.LTrue {
				t.Fatal("401 did not stop worker")
			}
			summary := parent.NewTable()
			summary.RawSetString("duration", lua.LNumber(2e6))
			summary.RawSetString("requests", lua.LNumber(tc.accounts*tc.workers+1))
			summary.RawSetString("bytes", lua.LNumber(5000))
			errors := parent.NewTable()
			for _, field := range []string{"connect", "read", "write", "timeout"} {
				errors.RawSetString(field, lua.LNumber(0))
			}
			summary.RawSetString("errors", errors)
			latency := parent.NewTable()
			latency.RawSetString("percentile", parent.NewFunction(func(l *lua.LState) int {
				if l.CheckNumber(2) == 95 {
					l.Push(lua.LNumber(15000))
				} else {
					l.Push(lua.LNumber(25000))
				}
				return 1
			}))
			if err := parent.CallByParam(lua.P{Fn: parent.GetGlobal("done"), NRet: 0, Protect: true}, summary, latency, parent.NewTable()); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(reportFile)
			if err != nil {
				t.Fatal(err)
			}
			var report struct {
				AccountsUsed int            `json:"accountsUsed"`
				P95          float64        `json:"p95Ms"`
				P99          float64        `json:"p99Ms"`
				Statuses     map[string]int `json:"statuses"`
			}
			if err := json.Unmarshal(data, &report); err != nil {
				t.Fatal(err, string(data))
			}
			if report.AccountsUsed != tc.accounts || report.P95 != 15 || report.P99 != 25 || report.Statuses["401"] != 1 || report.Statuses["200"] != tc.accounts*tc.workers {
				t.Fatalf("bad report: %+v", report)
			}
			if strings.Contains(string(data), "fake-token") {
				t.Fatal("report leaked token")
			}
		})
	}
}
