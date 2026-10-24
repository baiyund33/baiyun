package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const passwordEnvironment = "BAIYUN_LOADTEST_PASSWORD"

const (
	targetPhoneEnvironment    = "BAIYUN_LOADTEST_TARGET_PHONE"
	targetPasswordEnvironment = "BAIYUN_LOADTEST_TARGET_PASSWORD"
)

func (a *apiClient) targetLogin(ctx context.Context, o options) (login, error) {
	entry := account{Phone: strings.TrimSpace(a.environment(targetPhoneEnvironment)), ID: o.targetID, PasswordEnv: targetPasswordEnvironment}
	if entry.Phone == "" || len(entry.Phone) > 20 {
		return login{}, errors.New("请设置BAIYUN_LOADTEST_TARGET_PHONE为目标用户的登录账号")
	}
	result, err := a.login(ctx, o.userAPI, entry)
	if err != nil {
		return login{}, fmt.Errorf("目标用户登录失败或ID不匹配：%w", err)
	}
	return result, nil
}

type account struct {
	Phone       string `json:"phone"`
	ID          int64  `json:"id,omitempty"`
	PasswordEnv string `json:"passwordEnv,omitempty"`
}
type accountFile struct {
	Version  int       `json:"version"`
	Accounts []account `json:"accounts"`
}
type login struct {
	ID     int64  `json:"id"`
	Token  string `json:"accessToken"`
	Expire int64  `json:"accessExpire"`
}
type apiClient struct {
	client *http.Client
	// 控制台按每个任务保存凭据，不改全局环境；原CLI仍读取环境变量。
	credentials map[string]string
}

func (a *apiClient) environment(key string) string {
	if a.credentials != nil {
		return a.credentials[key]
	}
	return os.Getenv(key)
}

type httpFailure struct{ code int }

func (e httpFailure) Error() string {
	return fmt.Sprintf("HTTP %d（请在服务日志查看原因，工具不输出响应中的敏感信息）", e.code)
}

func newAPI(timeout time.Duration) *apiClient {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // 本机压测直连，避免系统代理把RPC/WS测试流量转走。
	return &apiClient{client: &http.Client{Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (a *apiClient) call(ctx context.Context, method, base, path, token string, input, output any) error {
	var data []byte
	var err error
	if input != nil {
		data, err = json.Marshal(input)
		if err != nil {
			return errors.New("请求编码失败")
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(base, "/")+path, bytes.NewReader(data))
	if err != nil {
		return errors.New("请求地址无效")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	// 保留错误链供内部分类；对外Error仍是固定脱敏说明。
	var phaseMu sync.Mutex
	phase := "connection_acquire"
	setPhase := func(value string) { phaseMu.Lock(); phase = value; phaseMu.Unlock() }
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		DNSStart:          func(httptrace.DNSStartInfo) { setPhase("dns") },
		ConnectStart:      func(string, string) { setPhase("tcp_connect") },
		TLSHandshakeStart: func() { setPhase("tls") },
		GotConn:           func(httptrace.GotConnInfo) { setPhase("http_response") },
	}))
	resp, err := a.client.Do(req)
	if err != nil {
		phaseMu.Lock()
		lastPhase := phase
		phaseMu.Unlock()
		return &setupRequestError{phase: lastPhase, message: "HTTP连接失败、超时或已取消", cause: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return httpFailure{resp.StatusCode}
	}
	if output == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(output); err != nil {
		return &setupRequestError{category: "response", phase: "http_body", message: "HTTP响应JSON无效", cause: err}
	}
	return nil
}

func passwordFor(a account) (string, error) {
	return passwordWithLookup(a, os.Getenv)
}

func passwordWithLookup(a account, lookup func(string) string) (string, error) {
	key := a.PasswordEnv
	if key == "" {
		key = passwordEnvironment
	}
	password := lookup(key)
	if password == "" || len(password) > 72 || strings.ContainsAny(password, " \t\r\n") {
		return "", errors.New("请通过账号指定的密码环境变量设置有效测试密码（1至72字节，不含空白）")
	}
	return password, nil
}

func (a *apiClient) login(ctx context.Context, base string, entry account) (login, error) {
	var result login
	password, err := passwordWithLookup(entry, a.environment)
	if err != nil {
		return result, &setupRequestError{category: "credentials", phase: "local", message: err.Error()}
	}
	err = a.call(ctx, "POST", base, "/api/user/login", "", map[string]string{"phone": entry.Phone, "password": password}, &result)
	if err != nil {
		return login{}, err
	}
	if result.ID <= 0 || result.Token == "" || result.Expire <= time.Now().Unix() || entry.ID != 0 && entry.ID != result.ID {
		return login{}, &setupRequestError{category: "identity", phase: "validation", message: "登录响应身份或有效期不符合账号清单"}
	}
	return result, nil
}

func readAccounts(path string, count int) (accountFile, error) {
	return readAccountsWithLookup(path, count, os.Getenv)
}

func readAccountsWithLookup(path string, count int, lookup func(string) string) (accountFile, error) {
	var f accountFile
	file, err := os.Open(path)
	if err != nil {
		return f, errors.New("无法打开账号清单，请先prepare或复制accounts.example.json填写已有账号")
	}
	defer file.Close()
	decoder := json.NewDecoder(io.LimitReader(file, 4<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&f); err != nil || f.Version != 1 || len(f.Accounts) < count {
		return f, errors.New("账号清单格式、版本或账号数量不正确")
	}
	if decoder.Decode(new(any)) != io.EOF {
		return f, errors.New("账号清单有多余内容")
	}
	seen := make(map[string]bool)
	for _, entry := range f.Accounts[:count] {
		if strings.TrimSpace(entry.Phone) == "" || len(entry.Phone) > 20 || seen[entry.Phone] || entry.ID < 0 {
			return f, errors.New("账号清单存在空账号、重复账号或非法字段")
		}
		seen[entry.Phone] = true
		if _, err := passwordWithLookup(entry, lookup); err != nil {
			return f, err
		}
	}
	return f, nil
}

// 临时文件写完才替换目标文件；不输出/持久化密码和登录令牌。
func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".loadtest-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	encoder := json.NewEncoder(f)
	encoder.SetIndent("", "  ")
	encodeErr := encoder.Encode(value)
	closeErr := f.Close()
	if encodeErr != nil {
		return encodeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

func prepare(ctx context.Context, o options, api *apiClient) error {
	password, err := passwordWithLookup(account{}, api.environment)
	if err != nil {
		return err
	}
	var target login
	if o.targetID > 0 {
		target, err = api.targetLogin(ctx, o)
		if err != nil {
			return err
		}
		// 目标必须是已有账号，不能被包含在本次生成的测试账号中。
		for i := 0; i < o.users; i++ {
			if fmt.Sprintf("%s%04d", o.phonePrefix, i) == strings.TrimSpace(api.environment(targetPhoneEnvironment)) {
				return errors.New("目标用户与生成的测试账号冲突，请更换phone-prefix")
			}
		}
	}
	manifest := accountFile{Version: 1, Accounts: make([]account, o.users)}
	oldCount := 0
	// 已有清单必须与此次前缀对应，避免误覆盖用户手写的其他账号清单。
	if data, err := os.ReadFile(o.accounts); err == nil {
		var old accountFile
		if json.Unmarshal(data, &old) != nil || old.Version != 1 || len(old.Accounts) > 10000 {
			return errors.New("已有清单不属于本次准备，请使用新的accounts路径")
		}
		for i, entry := range old.Accounts {
			if entry.Phone != fmt.Sprintf("%s%04d", o.phonePrefix, i) {
				return errors.New("已有清单前缀不一致，请使用新的accounts路径")
			}
		}
		oldCount = len(old.Accounts)
		if oldCount > len(manifest.Accounts) {
			manifest.Accounts = make([]account, oldCount)
		}
		copy(manifest.Accounts, old.Accounts)
	} else if !os.IsNotExist(err) {
		return errors.New("无法读取已有账号清单")
	}
	logins := make([]login, o.users)
	for i := 0; i < o.users; i++ {
		entry := account{Phone: fmt.Sprintf("%s%04d", o.phonePrefix, i)}
		registerErr := api.call(ctx, "POST", o.userAPI, "/api/user/register", "", map[string]string{
			"name": entry.Phone, "phone": entry.Phone, "password": password,
		}, nil)
		// 重复运行时允许已注册账号，但必须能够以本次密码正常登录。
		if registerErr != nil {
			var status httpFailure
			if !errors.As(registerErr, &status) || status.code != 400 && status.code != 409 {
				return fmt.Errorf("账号%d注册失败：%w", i+1, registerErr)
			}
		}
		result, err := api.login(ctx, o.userAPI, entry)
		if err != nil {
			return fmt.Errorf("账号%d登录失败：%w", i+1, err)
		}
		if o.targetID > 0 && result.ID == o.targetID {
			return errors.New("测试账号登录成目标用户，已停止准备")
		}
		entry.ID = result.ID
		manifest.Accounts[i], logins[i] = entry, result
		if o.preparationProgress != nil {
			o.preparationProgress("准备账号", i+1, o.users)
		}
		// 降低本次人数时，保留清单中的其他账号，之后增加人数仍能复用。
		partial := accountFile{Version: 1, Accounts: manifest.Accounts[:max(oldCount, i+1)]}
		if err := writeJSON(o.accounts, partial); err != nil {
			return errors.New("保存账号清单失败")
		}
		if (i+1)%10 == 0 || i+1 == o.users {
			fmt.Printf("账号准备 %d/%d\n", i+1, o.users)
		}
	}
	if o.connectionsOnly {
		return nil
	} // 在线容量测试只需独立账号，不访问好友接口。
	if o.targetID > 0 {
		for i, identity := range logins {
			if err := ensureFriendPair(ctx, o, api, identity, target); err != nil {
				return fmt.Errorf("测试用户%d与目标用户的好友关系准备失败：%w", i+1, err)
			}
			if (i+1)%10 == 0 || i+1 == o.users {
				fmt.Printf("目标用户好友关系 %d/%d\n", i+1, o.users)
			}
			if o.preparationProgress != nil {
				o.preparationProgress("准备好友关系", i+1, o.users)
			}
		}
		return nil
	}
	for i := 0; i < o.users; i += 2 {
		if err := ensureFriendPair(ctx, o, api, logins[i], logins[i+1]); err != nil {
			return fmt.Errorf("好友对%d准备失败：%w", i/2+1, err)
		}
		if o.preparationProgress != nil {
			o.preparationProgress("准备好友关系", i/2+1, o.users/2)
		}
	}
	return nil
}

func hasFriend(ctx context.Context, o options, api *apiClient, owner login, peer int64) (bool, error) {
	for page, pages := 1, 1; page <= pages; page++ {
		var data struct {
			Friends []struct {
				FriendUserID int64 `json:"friendUserId"`
			} `json:"friends"`
			Total int64 `json:"total"`
		}
		if err := api.call(ctx, "GET", o.socialAPI, fmt.Sprintf("/api/social/friends?page=%d&pageSize=50", page), owner.Token, nil, &data); err != nil {
			return false, err
		}
		if data.Total < 0 || data.Total > 1_000_000 {
			return false, errors.New("好友列表数量异常")
		}
		if page == 1 {
			pages = int((data.Total + 49) / 50)
		}
		for _, friend := range data.Friends {
			if friend.FriendUserID == peer {
				return true, nil
			}
		}
		if len(data.Friends) == 0 {
			break
		}
	}
	return false, nil
}

func pendingApplication(ctx context.Context, o options, api *apiClient, receiver login, from int64) (int64, error) {
	for page, pages := 1, 1; page <= pages; page++ {
		var data struct {
			Applications []struct {
				ID         int64 `json:"id"`
				FromUserID int64 `json:"fromUserId"`
				Status     int32 `json:"status"`
			} `json:"applications"`
			Total int64 `json:"total"`
		}
		if err := api.call(ctx, "GET", o.socialAPI, fmt.Sprintf("/api/social/friend/applications?page=%d&pageSize=50", page), receiver.Token, nil, &data); err != nil {
			return 0, err
		}
		if data.Total < 0 || data.Total > 1_000_000 {
			return 0, errors.New("好友申请数量异常")
		}
		if page == 1 {
			pages = int((data.Total + 49) / 50)
		}
		for _, item := range data.Applications {
			if item.FromUserID == from && item.Status == 0 && item.ID > 0 {
				return item.ID, nil
			}
		}
		if len(data.Applications) == 0 {
			break
		}
	}
	return 0, errors.New("未找到可接受的待处理申请")
}

func ensureFriendPair(ctx context.Context, o options, api *apiClient, a, b login) error {
	ab, err := hasFriend(ctx, o, api, a, b.ID)
	if err != nil {
		return err
	}
	ba, err := hasFriend(ctx, o, api, b, a.ID)
	if err != nil {
		return err
	}
	if ab && ba {
		return nil
	}
	if ab {
		a, b = b, a
	} // 从缺少关系的一方重新申请，兼容单向删除后的重跑。
	var result struct {
		ID int64 `json:"id"`
	}
	err = api.call(ctx, "POST", o.socialAPI, "/api/social/friend/apply", a.Token, map[string]any{"toUserId": b.ID, "message": "loadtest"}, &result)
	if err != nil {
		var status httpFailure
		if !errors.As(err, &status) || status.code != 400 && status.code != 409 {
			return err
		}
		result.ID, err = pendingApplication(ctx, o, api, b, a.ID)
		if err != nil {
			return err
		}
	}
	if result.ID <= 0 {
		return errors.New("申请响应缺少有效ID")
	}
	if err := api.call(ctx, "POST", o.socialAPI, fmt.Sprintf("/api/social/friend/applications/%d", result.ID), b.Token, map[string]int{"status": 1}, nil); err != nil {
		return err
	}
	ab, err = hasFriend(ctx, o, api, a, b.ID)
	if err != nil {
		return err
	}
	ba, err = hasFriend(ctx, o, api, b, a.ID)
	if err != nil {
		return err
	}
	if !ab || !ba {
		return errors.New("接受后仍未建立双向好友关系")
	}
	return nil
}
