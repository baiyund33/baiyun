package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/gorilla/websocket"
)

// secret: 验证 JWT 签名所需的密钥，与登录签发时一致
func authenticateWS(r *http.Request, secret string) (int64, time.Time, error) {
	// 浏览器通过子协议传入两项：baiyun、登录令牌。
	//从请求中取出baiyun、令牌
	protocols := websocket.Subprotocols(r)
	if len(protocols) != 2 || protocols[0] != "baiyun" {
		return 0, time.Time{}, errors.New("请先登录")
	}

	// 验证签名，限定使用登录接口相同的 HS256 算法。
	// protocols[1]	浏览器传来的完整 JWT，其中携带用户ID等数据
	token, err := jwt.Parse(
		protocols[1],
		func(token *jwt.Token) (any, error) {
			return []byte(secret), nil
		},
		jwt.WithValidMethods([]string{"HS256"}),
	)
	if err != nil || !token.Valid {
		return 0, time.Time{}, errors.New("登录令牌无效或已过期")
	}

	// 读取令牌里的数据，并要求存在有效期，  claims 可以理解为令牌携带的数据表，例如：
	// userId → "16"
	// exp    → 到期时间
	// iat    → 签发时间
	claims, ok := token.Claims.(jwt.MapClaims)
	// .(jwt.MapClaims) 是类型断言，把数据当作这种映射类型使用。
	// VerifyExpiresAt(..., true) 检查到期时间；这里的 true 表示必须存在 exp 字段。
	if !ok || !claims.VerifyExpiresAt(time.Now().Unix(), true) {
		return 0, time.Time{}, errors.New("登录令牌无效或已过期")
	}

	// 登录接口将 userId 写成字符串，这里取出并转换。
	userIDText, ok := claims["userId"].(string)
	if !ok {
		return 0, time.Time{}, errors.New("登录身份无效")
	}

	userID, err := strconv.ParseInt(userIDText, 10, 64)
	if err != nil || userID <= 0 {
		return 0, time.Time{}, errors.New("登录身份无效")
	}

	expires, ok := claims["exp"].(float64)
	if !ok {
		return 0, time.Time{}, errors.New("登录有效期无效")
	}
	return userID, time.Unix(int64(expires), 0), nil
}
