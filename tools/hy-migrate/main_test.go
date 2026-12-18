package main

import (
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQL(t *testing.T) {
	sql, _, e := script("../..")
	if e != nil || strings.Contains(sql, "COMMIT;") || strings.Contains(sql, "BEGIN;") {
		t.Fatal("transaction envelope")
	}
	for _, n := range added {
		if !strings.Contains(sql, "CREATE TABLE IF NOT EXISTS "+n+" (") {
			t.Fatal(n)
		}
	}
}
func TestPrepare(t *testing.T) {
	root := t.TempDir()
	runtime := filepath.Join(root, "runtime")
	body := "Auth:\n  AccessSecret: local-fixture-only\nAllowedOrigins: ['https://old.invalid']\nMongo:\n  Url: mongodb://example.invalid\n  Db: existing\nKafka:\n  Enabled: true\n"
	for _, f := range []string{"user/api/etc/user.yaml", "social/api/etc/social.yaml", "im/api/etc/im.yaml", "im/ws/etc/im.yaml"} {
		path := filepath.Join(root, "apps", f)
		if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(path, []byte(body), 0600); e != nil {
			t.Fatal(e)
		}
	}
	origin := "https://new.invalid"
	if e := prepare(root, runtime, origin); e != nil {
		t.Fatal(e)
	}
	key, _ := os.ReadFile(filepath.Join(runtime, "code-key"))
	if e := prepare(root, runtime, origin); e != nil {
		t.Fatal(e)
	}
	again, _ := os.ReadFile(filepath.Join(runtime, "code-key"))
	if len(key) != 64 || string(again) != string(key) {
		t.Fatal("key rotation")
	}
	raw, _ := os.ReadFile(filepath.Join(runtime, "im.yaml"))
	var cfg map[string]any
	if yaml.Unmarshal(raw, &cfg) != nil || len(cfg["AllowedOrigins"].([]any)) != 2 || cfg["Mongo"].(map[string]any)["Db"] != "existing" || cfg["Kafka"].(map[string]any)["Enabled"] != true {
		t.Fatal("lost settings")
	}
	if e := prepare(root, runtime, "https://bad.invalid/extra"); e == nil {
		t.Fatal("origin")
	}
	old, _ := os.ReadFile(filepath.Join(root, "apps/im/ws/etc/im.yaml"))
	if string(old) != body {
		t.Fatal("changed active config")
	}
}
