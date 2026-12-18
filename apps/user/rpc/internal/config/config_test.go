package config

import (
	"github.com/zeromicro/go-zero/core/conf"
	"strings"
	"testing"
)

func TestExampleReadCacheConfiguration(t *testing.T) {
	var c Config
	if err := conf.Load("../../etc/user.example.yaml", &c); err != nil {
		t.Fatal(err)
	}
	if c.Postgres.MaxOpenConns != 64 || !strings.Contains(c.Postgres.DataSource, "host=43.136.35.79 port=17890") {
		t.Fatal("PostgreSQL example host/port/pool mismatch")
	}
	if c.ReadCache.Enabled || c.ReadCache.Host != "redis:6379" || c.ReadCache.TTLSeconds != 60 {
		t.Fatal("unsafe/default cache config", c.ReadCache.Enabled, c.ReadCache.Host, c.ReadCache.TTLSeconds)
	}
	if c.ProfileEvents.Enabled || c.ProfileEvents.PublishTimeoutMs != 500 || c.ProfileEvents.Topic != "baiyun.user.profile_events.v1" {
		t.Fatal("unsafe/default profile events config", c.ProfileEvents)
	}
}
