package httpapi

import (
	"testing"

	"stock-manager/models"
	"stock-manager/services"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// 보유 고치기: 보내지 않은 값은 그대로, 음수와 잘못된 id 는 거절
func TestHoldingUpdateRoute(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Account{}, &models.Asset{}, &models.Holding{}); err != nil {
		t.Fatal(err)
	}
	h := models.Holding{AccountID: 1, AssetID: 1, Quantity: 10, AveragePrice: 100}
	db.Create(&h)
	r := gin.New()
	registerHoldingRoutes(r.Group("/api"), &Services{Holding: services.NewHoldingServiceWithDB(db)})

	for _, path := range []string{"/api/holdings/abc", "/api/holdings/0"} {
		if code, _ := call(r, "PUT", path, map[string]any{"quantity": 5}); code != 400 {
			t.Fatalf("PUT %s = %d, want 400", path, code)
		}
	}
	if code, _ := call(r, "PUT", "/api/holdings/1", map[string]any{"quantity": -1}); code == 200 {
		t.Fatal("negative quantity accepted")
	}
	if code, res := call(r, "PUT", "/api/holdings/1", map[string]any{"quantity": 5}); code != 200 || res["average_price"] != 100.0 || res["quantity"] != 5.0 {
		t.Fatalf("PUT = %d %v, want quantity 5 · average_price 100", code, res)
	}
}
