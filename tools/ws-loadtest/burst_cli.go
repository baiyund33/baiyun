package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func executeBurstCLI(ctx context.Context, o options) int {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	if !o.confirmWrite {
		fmt.Fprintln(os.Stderr, "需要-confirm-write确认真实消息写入")
		return 2
	}
	f, err := os.Open(o.burstConfig)
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法读取-burst-config配置")
		return 2
	}
	defer f.Close()
	var c burstConfig
	decoder := json.NewDecoder(io.LimitReader(f, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&c) != nil || decoder.Decode(new(any)) != io.EOF {
		fmt.Fprintln(os.Stderr, "配置JSON格式无效，请勿在配置中填写密码")
		return 2
	}
	if err = validateBurst(c); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if _, err = passwordFor(account{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	id := newRunID()
	path := o.report
	if path == "" {
		path = filepath.Join("tools", "ws-loadtest", "results", "burst-"+id+".json")
	}
	api := newAPI(time.Duration(c.TimeoutMs) * time.Millisecond)
	defer api.client.CloseIdleConnections()
	fmt.Printf("突发消息压测 %s：%d账号；只使用已有账号，不注册；好友准备=%t\n", id, c.Users, c.EnsureFriends)
	wait := c.WaitFor
	if wait == "" {
		wait = "stored"
	}
	limit := c.MaxInFlight
	if limit == 0 {
		limit = c.Users
	}
	fmt.Printf("发压等待=%s；全局在途上限=%d；受理不等于保存，unknown不自动重试\n", wait, limit)
	var last string
	var lastLine string
	lastLog := time.Time{}
	fmt.Println("统计版本=3：受理/保存确认/实收独立统计，最终精确百分位；报告包含发压CPU/内存/GC采样")
	report := runBurst(ctx, c, api, id, func(r burstReport) {
		phaseChanged := r.Phase != last
		if phaseChanged {
			fmt.Printf("阶段 %s\n", r.Phase)
			last = r.Phase
		}
		line := fmt.Sprintf("写入=%d 受理=%d 保存确认=%d 实收=%d 待保存确认=%d 待接收=%d 受理未知=%d 未解决未知=%d", r.Messages.Written, r.Messages.Accepted, r.Messages.Acknowledged, r.Messages.Received, r.Messages.MissingAck, r.Messages.MissingReceive, r.Messages.PublishUnknown, r.Messages.UnresolvedPublish)
		if phaseChanged || r.PercentilesFinal || line != lastLine && time.Since(lastLog) >= 5*time.Second {
			fmt.Println(line)
			lastLine = line
			lastLog = time.Now()
		}
	})
	if err = writeJSON(path, report); err != nil {
		fmt.Fprintln(os.Stderr, "报告保存失败")
		return 1
	}
	fmt.Printf("结果=%s；报告：%s\n", report.Status, path)
	if report.Status != "passed" {
		return 1
	}
	return 0
}
