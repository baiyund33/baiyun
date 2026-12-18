package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type httpLoginProgress struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Cancelled int `json:"cancelled"`
}

func validateHTTPAccounts(r httpBenchRequest) error {
	if _, err := passwordWithLookup(account{}, func(string) string { return r.Password }); err != nil {
		return errors.New("请输入1至72字节、不含空白的测试密码")
	}
	if r.AccountMode != "" && r.AccountMode != "single" && r.AccountMode != "multi" {
		return errors.New("账号模式无效，请更新前端和引擎")
	}
	if r.AccountMode != "multi" {
		if strings.TrimSpace(r.Phone) == "" || len(r.Phone) > 20 || strings.ContainsAny(r.Phone, " \t\r\n") || len(r.Accounts) != 0 {
			return errors.New("请输入单个服务器测试账号；多账号请切换模式")
		}
		return nil
	}
	if r.Phone != "" || len(r.Accounts) < 2 || len(r.Accounts) > 10000 {
		return errors.New("多账号模式需要2至10000个已有账号，请勿同时提交单账号")
	}
	seen := make(map[string]bool, len(r.Accounts))
	for _, phone := range r.Accounts {
		if phone == "" || len(phone) > 20 || strings.ContainsAny(phone, " \t\r\n") || seen[phone] {
			return errors.New("账号列表存在空项、重复项或无效账号，请检查后重试")
		}
		seen[phone] = true
	}
	// 一个固定好友ID通常不属于所有测试账号；先明确限制，避免大量403混淆性能结果。
	if strings.HasPrefix(r.Path, "/api/im/messages/") {
		return errors.New("多账号暂支持好友列表、群列表和最近会话；单聊历史请用单账号模式")
	}
	return nil
}

// 每个账号只登录一次，不把登录计入查询指标。不输出账号、密码、令牌或原始服务响应。
func loginHTTPAccounts(parent context.Context, r httpBenchRequest, progress func(httpLoginProgress)) ([]string, error) {
	phones := r.Accounts
	if r.AccountMode != "multi" {
		phones = []string{r.Phone}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	api := newAPI(time.Duration(r.TimeoutMs) * time.Millisecond)
	api.credentials = map[string]string{passwordEnvironment: r.Password}
	defer api.client.CloseIdleConnections()
	tokens := make([]string, len(phones))
	ids := make(map[int64]bool)
	state := httpLoginProgress{Total: len(phones)}
	var mu sync.Mutex
	var firstError error
	next := 0
	if progress != nil {
		progress(state)
	}
	var workers sync.WaitGroup
	for range min(4, len(phones)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				mu.Lock()
				if ctx.Err() != nil || next == len(phones) {
					mu.Unlock()
					return
				}
				i := next
				next++
				mu.Unlock()
				identity, err := api.login(ctx, r.Server, account{Phone: phones[i]})
				mu.Lock()
				state.Completed++
				if err == nil && ids[identity.ID] {
					err = errors.New("多个账号登录为同一用户")
				}
				switch {
				case err == nil:
					ids[identity.ID] = true
					tokens[i] = identity.Token
					state.Succeeded++
				case ctx.Err() != nil:
					state.Cancelled++
				default:
					state.Failed++
					if firstError == nil {
						var failure httpFailure
						reason := "连接超时、登录响应无效或身份重复，请核对账号和服务日志"
						if errors.As(err, &failure) {
							reason = fmt.Sprintf("HTTP %d，请核对账号密码和服务日志", failure.code)
						}
						firstError = fmt.Errorf("第%d个账号登录失败（%s）；未开始查询压测", i+1, reason)
						cancel()
					}
				}
				if progress != nil {
					progress(state)
				}
				mu.Unlock()
			}
		}()
	}
	workers.Wait()
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	if firstError != nil {
		return nil, firstError
	}
	return tokens, nil
}
