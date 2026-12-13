package services

import (
	"testing"

	"stock-manager/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// 월 스냅샷: 시세를 못 받은 종목은 0원(원화)이 아니라 지난 달 가격을 이어 쓰고, 이어 쓸 가격도 없으면 그달을 기록하지 않아 다음에 다시 한다
func TestMonthlySnapshotCarriesLastPrice(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Account{}, &models.Asset{}, &models.Holding{}, &models.PortfolioSnapshot{}); err != nil {
		t.Fatal(err)
	}
	acc := models.Account{Name: "토스"}
	db.Create(&acc)
	aapl := models.Asset{Ticker: "AAPL", Name: "Apple"}
	db.Create(&aapl)
	db.Create(&models.Holding{AccountID: acc.ID, AssetID: aapl.ID, Quantity: 2, AveragePrice: 100})

	prices := map[string]*CurrentPrice{"AAPL": {Price: 150, Currency: "USD"}}
	s := NewPortfolioSnapshotService(db, nil)
	s.fetchPrices = func([]string) map[string]*CurrentPrice { return prices }
	if err := s.recordSnapshot(2026, 11); err != nil {
		t.Fatal(err)
	}
	prices = map[string]*CurrentPrice{} // 12월 1일 시세 실패
	if err := s.recordSnapshot(2026, 12); err != nil {
		t.Fatal(err)
	}
	var dec models.PortfolioSnapshot
	db.Where("year = ? AND month = ?", 2026, 12).First(&dec)
	if dec.Price != 150 || dec.MarketValue != 300 || dec.Currency != "USD" {
		t.Fatalf("12월 = %+v (지난 달 가격을 이어 써야 함)", dec)
	}

	// 이어 쓸 가격이 없는 종목이 있으면 그달은 기록하지 않는다
	nw := models.Asset{Ticker: "NEWX", Name: "New"}
	db.Create(&nw)
	db.Create(&models.Holding{AccountID: acc.ID, AssetID: nw.ID, Quantity: 1, AveragePrice: 10})
	if err := s.recordSnapshot(2027, 1); err == nil {
		t.Fatal("가격을 모르는 종목이 있으면 오류여야 함")
	}
	var n int64
	db.Model(&models.PortfolioSnapshot{}).Where("year = ?", 2027).Count(&n)
	if n != 0 {
		t.Fatalf("2027-01 기록 = %d (없어야 함)", n)
	}

	// 다른 종목 시세는 받았는데 한 종목만 한 번도 시세가 없으면 그 종목만 0 으로 하고 그달은 남긴다
	prices = map[string]*CurrentPrice{"AAPL": {Price: 160, Currency: "USD"}}
	if err := s.recordSnapshot(2027, 2); err != nil {
		t.Fatal(err)
	}
	var feb []models.PortfolioSnapshot
	db.Where("year = ? AND month = ?", 2027, 2).Order("asset_id").Find(&feb)
	if len(feb) != 2 || feb[0].Price != 160 || feb[1].Price != 0 {
		t.Fatalf("2027-02 = %+v (AAPL 160, NEWX 0 두 줄이어야 함)", feb)
	}
}
