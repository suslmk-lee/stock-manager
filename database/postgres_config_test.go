package database

import (
	"crypto/x509"
	"encoding/pem"
	"testing"
)

// 비밀번호에 공백·따옴표·역슬래시가 있어도 그대로, Supabase 는 내장 루트 CA 로 인증서·호스트 이름까지 확인한다 (연결은 하지 않는다)
func TestPostgresConnConfig(t *testing.T) {
	const host = "aws-1-ap-northeast-2.pooler.supabase.com"
	const password = `p@ss w'rd"\x=1`
	t.Setenv("DB_HOST", host)
	t.Setenv("DB_PASSWORD", password)
	t.Setenv("DB_USER", "postgres.ref")
	t.Setenv("DB_PORT", "")
	t.Setenv("DB_NAME", "")
	t.Setenv("DB_SSLMODE", "")
	t.Setenv("DB_SSLROOTCERT", "")

	cfg, err := postgresConnConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Password != password || cfg.User != "postgres.ref" || cfg.Host != host || cfg.Port != 5432 || cfg.Database != "postgres" {
		t.Fatalf("연결 정보: user=%q password=%q host=%q port=%d db=%q", cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.Database)
	}
	tc := cfg.TLSConfig
	if tc == nil || tc.InsecureSkipVerify || tc.VerifyPeerCertificate != nil || tc.ServerName != host || tc.RootCAs == nil || len(cfg.Fallbacks) != 0 {
		t.Fatalf("Supabase 는 인증서를 확인해야 한다: %+v fallbacks=%d", tc, len(cfg.Fallbacks))
	}
	block, _ := pem.Decode(supabaseRootCA)
	ca, err := x509.ParseCertificate(block.Bytes)
	if err != nil || ca.Subject.CommonName != "Supabase Root 2021 CA" {
		t.Fatalf("내장 CA: %v %v", ca, err)
	}
	if _, err := ca.Verify(x509.VerifyOptions{Roots: tc.RootCAs, CurrentTime: ca.NotBefore}); err != nil {
		t.Fatalf("루트 목록에 Supabase CA 가 있어야 한다: %v", err)
	}

	// DB_SSLROOTCERT 를 주면 그 파일을 쓴다
	t.Setenv("DB_SSLROOTCERT", "/nowhere/ca.crt")
	if _, err := postgresConnConfig(); err == nil {
		t.Fatal("DB_SSLROOTCERT 파일을 읽어야 한다")
	}
	t.Setenv("DB_SSLROOTCERT", "")

	// prefer 는 예전처럼 확인 없이 (임시 탈출구)
	t.Setenv("DB_SSLMODE", "prefer")
	if cfg, err := postgresConnConfig(); err != nil || !cfg.TLSConfig.InsecureSkipVerify {
		t.Fatalf("prefer: %+v %v", cfg.TLSConfig, err)
	}

	// 다른 호스트는 그대로
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("DB_HOST", "db.example.com")
	if cfg, err := postgresConnConfig(); err != nil || !cfg.TLSConfig.InsecureSkipVerify || cfg.TLSConfig.RootCAs != nil {
		t.Fatalf("다른 호스트: %+v %v", cfg.TLSConfig, err)
	}
}
