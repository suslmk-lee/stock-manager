package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// 잘못된 id(글자·음수·0·너무 큰 수)는 서비스까지 가지 않고 400 (예전엔 0 이나 엉뚱한 수로 조회해 500 "not found")
func TestBadIDParamIs400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	api := r.Group("/api")
	s := &Services{} // 서비스까지 가면 nil 이라 패닉 — 400 에서 멈춰야 한다
	registerAccountRoutes(api, s)
	registerAssetRoutes(api, s)
	registerDividendRoutes(api, s)
	registerUtilityRoutes(api, s)

	paths := []struct{ method, path string }{
		{"GET", "/api/accounts/%s"}, {"PUT", "/api/accounts/%s"}, {"DELETE", "/api/accounts/%s"},
		{"GET", "/api/accounts/%s/dividends"}, {"GET", "/api/accounts/%s/holdings"}, {"GET", "/api/accounts/%s/transactions"},
		{"PUT", "/api/assets/%s"}, {"DELETE", "/api/assets/%s"}, {"GET", "/api/assets/%s/transactions"},
		{"PUT", "/api/dividends/%s"}, {"DELETE", "/api/dividends/%s"}, {"GET", "/api/dividends/monthly/account/%s"},
		{"GET", "/api/snapshots/account/%s"}, {"GET", "/api/snapshots/account/%s/monthly"}, {"GET", "/api/snapshots/asset/%s"},
		{"GET", "/api/realized-pnl/account/%s"}, {"GET", "/api/realized-pnl/asset/%s"},
	}
	for _, p := range paths {
		for _, bad := range []string{"abc", "-1", "0", "4294967296"} {
			req := httptest.NewRequest(p.method, strings.Replace(p.path, "%s", bad, 1), nil)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Errorf("%s %s: %d, want 400", p.method, req.URL.Path, w.Code)
			}
		}
	}
}
