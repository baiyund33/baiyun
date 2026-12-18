package main

import (
	"errors"
	"io"
	"net"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const maxDisconnectDetails = 100

// 只保留定位连接需要的信息，不保存令牌、账号密码或任意服务端返回文本。
type disconnectDetail struct {
	At        string `json:"at"`
	UserID    int64  `json:"userId"`
	CloseCode int    `json:"closeCode"`
	Category  string `json:"category"`
	Error     string `json:"error"`
}

func describeDisconnect(userID int64, err error) disconnectDetail {
	d := disconnectDetail{At: time.Now().UTC().Format(time.RFC3339Nano), UserID: userID,
		Category: "read_error", Error: "读取连接失败；请结合服务端日志定位"}
	var closeErr *websocket.CloseError
	var netErr net.Error
	switch {
	case errors.As(err, &closeErr):
		d.CloseCode = closeErr.Code
		d.Category, d.Error = "websocket_close", "连接收到关闭状态；不代表工具正常收尾"
		if closeErr.Code == websocket.CloseAbnormalClosure {
			d.Error = "连接异常结束，未收到完整关闭帧（1006为本地观察值）"
		}
		if closeErr.Text == "连接超时" {
			d.Error = "对端关闭原因为：连接超时"
		}
	case errors.As(err, &netErr) && netErr.Timeout():
		d.Category, d.Error = "timeout", "连接读取或控制帧写入超时"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		d.Category, d.Error = "eof", "连接提前结束"
	case errors.Is(err, net.ErrClosed):
		d.Category, d.Error = "connection_closed", "底层网络连接已关闭"
	default:
		// 跨平台系统错误分类；仅输出固定文案，避免原始错误携带URL或凭据。
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "reset") || strings.Contains(message, "forcibly closed") {
			d.Category, d.Error = "connection_reset", "网络连接被重置；无法仅凭此确定由哪一端触发"
		} else if errors.As(err, &netErr) {
			d.Category, d.Error = "network_error", "底层网络读写失败；请对照网络和服务端日志"
		}
	}
	return d
}

// 调用方必须持有统计锁。明细限量，断线总数仍完整累计。
func appendDisconnect(details []disconnectDetail, omitted *int, userID int64, err error) []disconnectDetail {
	if len(details) >= maxDisconnectDetails {
		(*omitted)++
		return details
	}
	return append(details, describeDisconnect(userID, err))
}
