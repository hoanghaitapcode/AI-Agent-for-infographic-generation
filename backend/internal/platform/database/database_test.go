package database

import (
	"testing"
	"time"
)

func TestParseConfigRejectsMissingURL(t *testing.T) {
	if _, err := ParseConfig("  "); err == nil {
		t.Fatal("expected missing DATABASE_URL to fail")
	}
}

func TestParseConfigAppliesPoolLimits(t *testing.T) {
	config, err := ParseConfig("postgresql://user:password@localhost:5432/infocraft?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if config.MaxConns != 5 || config.MinConns != 0 {
		t.Fatalf("unexpected pool size: min=%d max=%d", config.MinConns, config.MaxConns)
	}
	if config.MaxConnLifetime != 30*time.Minute || config.MaxConnIdleTime != 5*time.Minute {
		t.Fatal("unexpected connection lifetime settings")
	}
	if config.ConnConfig.ConnectTimeout != 10*time.Second {
		t.Fatalf("unexpected connect timeout: %s", config.ConnConfig.ConnectTimeout)
	}
}
