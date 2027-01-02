package config

import (
	"crypto/tls"
	"testing"
)

func TestRedisTLSIdentity(t *testing.T) {
	o := RedisOptions{Host: "cache.internal", Port: 6379, TLS: &TLSClientOptions{}}
	c := o.ToRedisOptions().TLSConfig
	if c.InsecureSkipVerify || c.ServerName != o.Host || c.MinVersion < tls.VersionTLS12 {
		t.Fatal("Redis TLS policy")
	}
}
