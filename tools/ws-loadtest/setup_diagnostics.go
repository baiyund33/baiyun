package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"syscall"
	"time"
)

const setupFailureSampleLimit = 50

// Error只返回固定说明；Unwrap供内部分类使用，原始URL/响应/令牌不进入日志。
type setupRequestError struct {
	category, phase, message string
	cause                    error
}

func (e *setupRequestError) Error() string { return e.message }
func (e *setupRequestError) Unwrap() error { return e.cause }

type setupFailure struct {
	At           string  `json:"at"`
	Stage        string  `json:"stage"`
	AccountIndex int     `json:"accountIndex"`
	UserID       int64   `json:"userId,omitempty"`
	Category     string  `json:"category"`
	Phase        string  `json:"phase"`
	HTTPStatus   int     `json:"httpStatus,omitempty"`
	SocketCode   uint64  `json:"socketCode,omitempty"`
	DurationMs   float64 `json:"durationMs"`
	Message      string  `json:"message"`
}

func classifySetupFailure(err error, status int, phase string) (string, string, uint64) {
	var requestErr *setupRequestError
	if errors.As(err, &requestErr) {
		if requestErr.phase != "" {
			phase = requestErr.phase
		}
		if requestErr.category != "" {
			return requestErr.category, phase, 0
		}
	}
	var httpErr httpFailure
	if errors.As(err, &httpErr) {
		status = httpErr.code
	}
	if status != 0 && status != 101 {
		return "http", phase, 0
	}
	if errors.Is(err, context.Canceled) {
		return "cancelled", phase, 0
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns", "dns", 0
	}
	var socketErr syscall.Errno
	errors.As(err, &socketErr)
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		phase = "tcp_connect"
	}
	var timeout net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &timeout) && timeout.Timeout() {
		return "timeout", phase, uint64(socketErr)
	}
	var verifyErr *tls.CertificateVerificationError
	var authorityErr x509.UnknownAuthorityError
	var hostnameErr x509.HostnameError
	var certErr x509.CertificateInvalidError
	var recordErr tls.RecordHeaderError
	if errors.As(err, &verifyErr) || errors.As(err, &authorityErr) || errors.As(err, &hostnameErr) || errors.As(err, &certErr) || errors.As(err, &recordErr) {
		return "tls", "tls", uint64(socketErr)
	}
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return "tcp", phase, uint64(socketErr)
	}
	if socketErr != 0 {
		return "socket", phase, uint64(socketErr)
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "eof", phase, 0
	}
	if status == 101 || err == nil {
		return "protocol", phase, 0
	}
	return "unknown", phase, 0
}

// 调用者持有metrics锁；总数完整保存，明细限量且只存固定说明和白名单数值。
func recordSetupFailure(report *loadReport, stage string, index int, userID int64, elapsed time.Duration, err error, status int, phase string) {
	var httpErr httpFailure
	if errors.As(err, &httpErr) {
		status = httpErr.code
	}
	category, phase, socketCode := classifySetupFailure(err, status, phase)
	if report.SetupFailureCounts == nil {
		report.SetupFailureCounts = make(map[string]int)
	}
	key := stage + "/" + phase + "/" + category
	if status != 0 {
		key += fmt.Sprintf("/HTTP_%d", status)
	}
	report.SetupFailureCounts[key]++
	if len(report.SetupFailures) >= setupFailureSampleLimit {
		report.SetupFailuresOmitted++
		return
	}
	message := map[string]string{
		"http": "收到HTTP响应，状态不符合预期；请对照服务日志",
		"dns":  "域名解析失败", "tcp": "TCP连接建立失败", "tls": "TLS协议或证书验证失败",
		"socket": "底层socket错误，参考系统错误码", "timeout": "请求超时；phase表示最后观察阶段，不等于已证实的瓶颈",
		"eof": "对端提前结束连接，未完成预期响应", "protocol": "WS升级或子协议校验失败",
		"response": "登录响应JSON无效或读取失败", "identity": "登录身份或有效期不符合账号清单",
		"credentials": "本机测试凭据配置无效", "cancelled": "请求已取消", "unknown": "未分类错误，需要结合服务日志定位",
	}[category]
	report.SetupFailures = append(report.SetupFailures, setupFailure{At: time.Now().UTC().Format(time.RFC3339Nano), Stage: stage, AccountIndex: index + 1, UserID: userID,
		Category: category, Phase: phase, HTTPStatus: status, SocketCode: socketCode, DurationMs: float64(elapsed) / float64(time.Millisecond), Message: message})
}
