package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// 只生成独立运行副本；保留现网聊天库、Etcd、Kafka、来源白名单和签名。
func prepare(project, out, origin string) error {
	u, e := url.Parse(origin)
	if e != nil || u.Hostname() == "" || u.User != nil || origin != u.Scheme+"://"+u.Host || !(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1") {
		return errors.New("invalid site origin")
	}
	var jwt string
	var ws map[string]any
	for _, name := range []string{"user/api/etc/user.yaml", "social/api/etc/social.yaml", "im/api/etc/im.yaml", "im/ws/etc/im.yaml"} {
		raw, e := os.ReadFile(filepath.Join(project, "apps", name))
		if e != nil {
			return e
		}
		var doc map[string]any
		if e = yaml.Unmarshal(raw, &doc); e != nil {
			return e
		}
		auth, _ := doc["Auth"].(map[string]any)
		key, _ := auth["AccessSecret"].(string)
		if len(key) < 8 || strings.ContainsAny(key, "\n\r'\\") || strings.HasPrefix(key, "CHANGE_ME") || strings.Contains(key, "${") || jwt != "" && jwt != key {
			return errors.New("check service JWT configuration")
		}
		jwt = key
		ws = doc
	}
	mongo, _ := ws["Mongo"].(map[string]any)
	if mongo["Url"] == nil || mongo["Db"] == nil || ws["InquiryOnly"] == true {
		return errors.New("missing IM store")
	}
	origins, ok := ws["AllowedOrigins"].([]any)
	if !ok {
		return errors.New("missing origins")
	}
	found := false
	for _, v := range origins {
		if v == origin {
			found = true
		}
	}
	if !found {
		ws["AllowedOrigins"] = append(origins, origin)
	}
	ws["AccountRpc"] = map[string]any{"Endpoints": []string{"account-rpc:8083"}}
	data, e := yaml.Marshal(ws)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(out, 0700); e != nil {
		return e
	}
	if e = os.Chmod(out, 0700); e != nil {
		return e
	}
	path := filepath.Join(out, "code-key")
	secret, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		buf := make([]byte, 32)
		if _, e = rand.Read(buf); e != nil {
			return e
		}
		secret = []byte(hex.EncodeToString(buf))
		f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if e != nil {
			return e
		}
		_, e = f.Write(secret)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	} else if e != nil {
		return e
	}
	if _, e = hex.DecodeString(string(secret)); len(secret) != 64 || e != nil || string(secret) == jwt {
		return errors.New("invalid promotion key")
	}
	if e = os.WriteFile(filepath.Join(out, "im.yaml"), data, 0600); e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(out, "release.env"), []byte("HY09_JWT_SECRET='"+jwt+"'\nHY09_CODE_KEY='"+string(secret)+"'\n"), 0600)
}
