package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// 내장 API 서버는 이 PC 에서 띄운 화면만 받는다
func TestIsLocalOrigin(t *testing.T) {
	for _, ok := range []string{"http://localhost", "http://localhost:5173", "http://127.0.0.1:5200"} {
		if !isLocalOrigin(ok) {
			t.Errorf("%s 는 받아야 한다", ok)
		}
	}
	for _, bad := range []string{"", "https://evil.example", "http://localhost.evil.example", "http://127.0.0.1.nip.io:80", "http://192.168.0.10:5173", "null"} {
		if isLocalOrigin(bad) {
			t.Errorf("%s 는 받으면 안 된다", bad)
		}
	}
}

// 내장 API 서버는 Host 가 127.0.0.1·localhost 인 요청만 받는다 (DNS 리바인딩)
func TestLocalHostOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(localHostOnly("8080"))
	r.GET("/api/x", func(c *gin.Context) { c.Status(http.StatusOK) })
	for host, want := range map[string]int{
		"127.0.0.1:8080": 200, "localhost:8080": 200,
		"evil.example:8080": 403, "127.0.0.1.nip.io:8080": 403, "localhost": 403, "127.0.0.1:9999": 403, "": 403,
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/x", nil)
		req.Host = host
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("Host %q: %d, want %d", host, w.Code, want)
		}
	}
}
