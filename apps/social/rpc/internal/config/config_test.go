package config

import (
	"github.com/zeromicro/go-zero/core/conf"
	"os"
	"strings"
	"testing"
)

func TestExampleReadCacheConfiguration(t *testing.T) {
	var c Config
	if err := conf.Load("../../etc/social.example.yaml", &c); err != nil {
		t.Fatal(err)
	}
	if c.Postgres.MaxOpenConns != 64 || !strings.Contains(c.Postgres.DataSource, "host=43.136.35.79 port=17890") {
		t.Fatal("PostgreSQL example host/port/pool mismatch")
	}
	if c.ReadCache.Enabled || c.ReadCache.Host != "redis:6379" || c.ReadCache.TTLSeconds != 60 {
		t.Fatal("unsafe/default cache config", c.ReadCache.Enabled, c.ReadCache.Host, c.ReadCache.TTLSeconds)
	}
	if c.ProfileEvents.Enabled || c.ProfileEvents.QueryBatchSize != 200 || c.ProfileEvents.InvalidateBatchSize != 100 {
		t.Fatal("unsafe/default profile events config", c.ProfileEvents)
	}
}

func TestPermissionCacheSwitchIsIndependentAndDisabledInExample(t *testing.T) {
	data, err := os.ReadFile("../../etc/social.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var off Config
	if err := conf.LoadFromYamlBytes(data, &off); err != nil {
		t.Fatal(err)
	}
	if off.PermissionCache.Enabled || off.PermissionCache.TTLSeconds != 30 || off.PermissionCache.Host != "redis:6379" {
		t.Fatal("unsafe permission cache example")
	}
	changed := strings.Replace(strings.ReplaceAll(string(data), "\r\n", "\n"), "PermissionCache:\n  Enabled: false", "PermissionCache:\n  Enabled: true", 1)
	var on Config
	if err := conf.LoadFromYamlBytes([]byte(changed), &on); err != nil {
		t.Fatal(err)
	}
	if !on.PermissionCache.Enabled || on.ReadCache.Enabled {
		t.Fatal("permission cache switch coupled to list cache")
	}
	// 服务器旧配置没有新字段时同样获得有界默认值。
	lines := strings.Split(changed, "\n")
	var old []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "DialTimeoutMs:") || strings.HasPrefix(trimmed, "PoolSize:") || strings.HasPrefix(trimmed, "MinIdleConns:") || strings.HasPrefix(trimmed, "FailureThreshold:") || strings.HasPrefix(trimmed, "RecoveryBackoffMs:") {
			continue
		}
		old = append(old, line)
	}
	var legacy Config
	if err := conf.LoadFromYamlBytes([]byte(strings.Join(old, "\n")), &legacy); err != nil {
		t.Fatal(err)
	}
	p := legacy.PermissionCache
	if p.DialTimeoutMs != 500 || p.PoolSize != 64 || p.MinIdleConns != 8 || p.FailureThreshold != 8 || p.RecoveryBackoffMs != 500 {
		t.Fatal("legacy config lost resilience defaults")
	}
}
