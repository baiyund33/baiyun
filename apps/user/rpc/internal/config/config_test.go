package config

import (
	"github.com/zeromicro/go-zero/core/conf"
	"testing"
)

func TestExampleReadCacheConfiguration(t *testing.T) {
	var c Config
	if err := conf.Load("../../etc/user.example.yaml", &c); err != nil {
		t.Fatal(err)
	}
	if c.ReadCache.Enabled || c.ReadCache.Host != "redis:6379" || c.ReadCache.TTLSeconds != 60 {
		t.Fatal("unsafe/default cache config", c.ReadCache.Enabled, c.ReadCache.Host, c.ReadCache.TTLSeconds)
	}
}
