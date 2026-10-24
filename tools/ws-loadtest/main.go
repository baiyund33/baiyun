// ws-loadtest 通过公开HTTP和WS接口准备账号、执行单聊压测，不直接操作数据库。
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultUsers       = 100 // 在IDE直接运行时，修改这里即可调整人数；-users仍可覆盖。
	defaultMode        = "all"
	defaultPhonePrefix = "loadtest"
)

type options struct {
	burstConfig                              string
	confirmWrite                             bool
	mode, accounts, report, phonePrefix      string
	userAPI, socialAPI, wsURL, origin        string
	users                                    int
	loginConcurrency, connectConcurrency     int
	targetID                                 int64
	duration, interval, ramp, timeout, drain time.Duration
	preparationProgress                      func(string, int, int)
	loadProgress                             func(loadReport)
	connectionsOnly                          bool
}

func parseOptions(args []string, output io.Writer) (options, error) {
	var o options
	f := flag.NewFlagSet("ws-loadtest", flag.ContinueOnError)
	f.SetOutput(output)
	f.StringVar(&o.burstConfig, "burst-config", "", "突发消息压测JSON配置（不含密码）")
	f.BoolVar(&o.confirmWrite, "confirm-write", false, "确认突发测试会真实写入消息")
	f.StringVar(&o.mode, "mode", defaultMode, "all自动准备并压测；prepare仅准备；run仅压测；dashboard本机前端控制；burst定速突发消息")
	f.IntVar(&o.users, "users", defaultUsers, "测试用户数量；默认偶数配对，指定target-id时全部发给目标用户")
	f.IntVar(&o.loginConcurrency, "login-concurrency", 10, "仅在线模式登录并发，1至100")
	f.IntVar(&o.connectConcurrency, "connect-concurrency", 20, "仅在线模式握手并发，1至200；仍受全局ramp间隔约束")
	f.BoolVar(&o.connectionsOnly, "connections-only", false, "仅保持独立用户在线连接，不准备好友或发送消息")
	f.Int64Var(&o.targetID, "target-id", 0, "集中接收用户ID；0为原配对模式，目标凭据读取TARGET环境变量")
	f.StringVar(&o.accounts, "accounts", "tools/ws-loadtest/accounts.local.json", "账号清单路径，不保存密码或JWT")
	f.StringVar(&o.phonePrefix, "phone-prefix", defaultPhonePrefix, "自动生成账号的专用前缀，追加4位编号")
	f.StringVar(&o.userAPI, "user-api", "http://localhost:8888", "用户API地址")
	f.StringVar(&o.socialAPI, "social-api", "http://localhost:8889", "社交API地址")
	f.StringVar(&o.wsURL, "ws", "ws://localhost:8890/ws", "WebSocket地址")
	f.StringVar(&o.origin, "origin", "http://localhost:3000", "必须符合WS来源白名单")
	f.DurationVar(&o.duration, "duration", time.Minute, "建立全部连接后的发送时长")
	f.DurationVar(&o.interval, "interval", 5*time.Second, "每个用户的发送间隔，首条立即发送")
	f.DurationVar(&o.ramp, "ramp", 100*time.Millisecond, "建立相邻两条连接的间隔")
	f.DurationVar(&o.timeout, "timeout", 10*time.Second, "单次HTTP、握手、写入和发送确认超时")
	f.DurationVar(&o.drain, "drain", 10*time.Second, "停止发送后等待接收方消息的最长时间")
	f.StringVar(&o.report, "report", "", "JSON报告路径，默认tools/ws-loadtest/results/<批次>.json")
	if err := f.Parse(args); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, errors.New("不支持位置参数，请使用 -help")
	}
	if o.mode != "all" && o.mode != "prepare" && o.mode != "run" && o.mode != "dashboard" && o.mode != "burst" {
		return o, errors.New("mode只允许all、prepare、run、dashboard或burst")
	}
	if o.connectionsOnly && o.targetID != 0 {
		return o, errors.New("仅在线连接模式不使用集中接收目标")
	}
	if o.loginConcurrency < 1 || o.loginConcurrency > 100 || o.connectConcurrency < 1 || o.connectConcurrency > 200 {
		return o, errors.New("login-concurrency为1至100，connect-concurrency为1至200")
	}
	if o.targetID < 0 || o.users < 1 || o.users > 10000 || !o.connectionsOnly && o.targetID == 0 && (o.users < 2 || o.users%2 != 0) {
		return o, errors.New("users为1至10000；配对模式必须是至少2人的偶数，target-id不能为负数")
	}
	if o.duration <= 0 || o.interval <= 0 || o.timeout <= 0 || o.drain < 0 || o.ramp < 0 {
		return o, errors.New("duration/interval/timeout必须大于0，ramp/drain不能小于0")
	}
	// 本工具记录每条消息的确认和接收结果，限制单次计划规模以免压测端耗尽内存。
	if !o.connectionsOnly && float64(o.users)*(1+float64(o.duration/o.interval)) > 1_000_000 {
		return o, errors.New("单次计划消息超过100万，请减少users、duration或增加interval")
	}
	for _, endpoint := range []struct{ value, schemes string }{
		{o.userAPI, "http,https"}, {o.socialAPI, "http,https"}, {o.wsURL, "ws,wss"}, {o.origin, "http,https"},
	} {
		u, err := url.Parse(endpoint.value)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			!strings.Contains(","+endpoint.schemes+",", ","+u.Scheme+",") {
			return o, errors.New("服务地址必须是无账号、查询参数和片段的有效URL")
		}
		if endpoint.value != o.wsURL && u.Path != "" && u.Path != "/" {
			return o, errors.New("API和Origin地址只填写协议、主机和端口")
		}
	}
	if o.mode != "run" {
		if len(o.phonePrefix) == 0 || len(o.phonePrefix) > 16 {
			return o, errors.New("自动准备需要1至16位phone-prefix")
		}
		for _, c := range o.phonePrefix {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
				return o, errors.New("phone-prefix只允许英文字母、数字或下划线")
			}
		}
	}
	return o, nil
}

func newRunID() string {
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		panic("无法生成测试批次")
	}
	return time.Now().UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(suffix[:])
}

func execute(args []string) int {
	o, err := parseOptions(args, os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if o.mode == "dashboard" {
		return serveDashboard(ctx)
	}
	if o.mode == "burst" {
		return executeBurstCLI(ctx, o)
	}
	api := newAPI(o.timeout)
	defer api.client.CloseIdleConnections()
	if o.mode == "all" || o.mode == "prepare" {
		friendPairs := o.users / 2
		if o.targetID > 0 {
			friendPairs = o.users
		}
		if o.connectionsOnly {
			friendPairs = 0
		}
		fmt.Printf("自动准备%d个测试账号和%d对双向好友关系…\n", o.users, friendPairs)
		if err := prepare(ctx, o, api); err != nil {
			fmt.Fprintln(os.Stderr, "准备失败：", err)
			return 1
		}
		fmt.Printf("准备完成：%d个账号、%d对好友。账号清单：%s\n", o.users, friendPairs, o.accounts)
		if o.mode == "prepare" {
			return 0
		}
	}
	manifest, err := readAccounts(o.accounts, o.users)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	runID := newRunID()
	if o.report == "" {
		o.report = filepath.Join("tools", "ws-loadtest", "results", runID+".json")
	}
	report, runErr := runLoad(ctx, o, api, manifest.Accounts[:o.users], runID)
	if err := writeJSON(o.report, report); err != nil {
		fmt.Fprintln(os.Stderr, "报告保存失败")
		return 1
	}
	if o.connectionsOnly {
		fmt.Printf("结果=%s 目标=%d 握手成功=%d 在线峰值=%d 结束前在线=%d 握手失败=%d 异常断线=%d\n", report.Status, o.users, report.Connected, report.PeakConnections, report.OnlineAtEnd, report.ConnectionFailures, report.Disconnects)
		fmt.Printf("握手P95=%.2fms P99=%.2fms 保持=%.2fs；报告：%s\n", report.HandshakeLatency.P95, report.HandshakeLatency.P99, report.HoldSeconds, o.report)
	} else {
		fmt.Printf("结果=%s 用户=%d 已连接=%d 尝试=%d 写入=%d 保存确认=%d 实收=%d 缺保存确认=%d 缺接收=%d\n",
			report.Status, o.users, report.Connected, report.Attempted, report.Written, report.Acknowledged,
			report.Received, report.MissingAck, report.MissingReceive)
		fmt.Printf("Kafka受理=%d 受理未知=%d 未解决未知=%d 受理P95=%.2fms P99=%.2fms；受理不等于保存\n", report.Accepted, report.PublishUnknown, report.UnresolvedPublish, report.AcceptanceLatency.P95, report.AcceptanceLatency.P99)
		fmt.Printf("接收延迟ms P50=%.2f P95=%.2f P99=%.2f；报告：%s\n", report.ReceiveLatency.P50,
			report.ReceiveLatency.P95, report.ReceiveLatency.P99, o.report)
	}
	if runErr != nil {
		fmt.Fprintln(os.Stderr, "压测未通过：", runErr)
		return 1
	}
	return 0
}

func main() { os.Exit(execute(os.Args[1:])) }
