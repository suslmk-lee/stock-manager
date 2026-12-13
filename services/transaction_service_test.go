package services

import (
	"testing"

	"stock-manager/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

type txFixture struct {
	svc   *TransactionService
	db    *gorm.DB
	acc   models.Account
	asset models.Asset
}

func newTxFixture(t *testing.T, accCurrency, ticker string) *txFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Account{}, &models.Asset{}, &models.Holding{}, &models.Transaction{}, &models.RealizedPnL{}); err != nil {
		t.Fatal(err)
	}
	f := &txFixture{svc: NewTransactionServiceWithDB(db), db: db}
	f.acc = models.Account{Name: "계좌", Broker: "테스트", MarketType: models.MarketTypeInternational, Currency: accCurrency}
	f.asset = models.Asset{Ticker: ticker, Name: ticker, Type: models.AssetTypeStock}
	if err := db.Create(&f.acc).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&f.asset).Error; err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *txFixture) trade(t *testing.T, typ models.TransactionType, day string, price, qty float64) *models.Transaction {
	t.Helper()
	tx, err := f.svc.CreateTransaction(CreateTransactionRequest{AccountID: f.acc.ID, AssetID: f.asset.ID, Type: typ, Date: accDay(day), Price: price, Quantity: qty})
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

func (f *txFixture) holding(t *testing.T) (qty, avg float64, ok bool) {
	t.Helper()
	var h models.Holding
	if err := f.db.Where("account_id = ? AND asset_id = ?", f.acc.ID, f.asset.ID).Limit(1).Find(&h).Error; err != nil {
		t.Fatal(err)
	}
	return h.Quantity, h.AveragePrice, h.ID != 0
}

func (f *txFixture) pnl(t *testing.T, txID uint) models.RealizedPnL {
	t.Helper()
	var p models.RealizedPnL
	if err := f.db.Where("transaction_id = ?", txID).First(&p).Error; err != nil {
		t.Fatal(err)
	}
	return p
}

// 지난 매도의 메모만 고쳐도 평단가·실현손익이 그대로여야 한다 (뒤의 매수를 무시하고 오늘 보유에서 되돌리면 150→133.33, 250→83.33)
func TestUpdatePastSellKeepsLaterBuys(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 5)
	f.trade(t, models.TransactionTypeBuy, "2026-03-05", 200, 5)

	if _, err := f.svc.UpdateTransaction(sell.ID, CreateTransactionRequest{Type: sell.Type, Date: sell.Date, Price: 150, Quantity: 5, Notes: "메모"}); err != nil {
		t.Fatal(err)
	}
	if q, avg, _ := f.holding(t); !near(q, 10) || !near(avg, 150) {
		t.Fatalf("holding = %v @ %v, want 10 @ 150", q, avg)
	}
	if p := f.pnl(t, sell.ID); !near(p.Profit, 250) || !near(p.BuyAvgPrice, 100) || p.Notes != "메모" {
		t.Fatalf("pnl = %+v, want profit 250 at avg 100", p)
	}
}

// 첫 매수를 지우면 뒤 매도의 평단가·실현손익도 다시 계산한다
func TestDeletePastBuyRecomputesLaterSell(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	first := f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	f.trade(t, models.TransactionTypeBuy, "2026-02-05", 200, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-03-05", 300, 5)

	if err := f.svc.DeleteTransaction(first.ID); err != nil {
		t.Fatal(err)
	}
	if q, avg, _ := f.holding(t); !near(q, 5) || !near(avg, 200) {
		t.Fatalf("holding = %v @ %v, want 5 @ 200", q, avg)
	}
	if p := f.pnl(t, sell.ID); !near(p.BuyAvgPrice, 200) || !near(p.Profit, 500) {
		t.Fatalf("pnl = %+v, want profit 500 at avg 200", p)
	}
}

// 뒤 매도가 기대는 매수는 지울 수 없다 — 오류, 아무것도 바뀌지 않는다
func TestDeleteBuyNeededByLaterSellFails(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	buy := f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 5)

	if err := f.svc.DeleteTransaction(buy.ID); err == nil {
		t.Fatal("want error")
	}
	if q, avg, _ := f.holding(t); !near(q, 5) || !near(avg, 100) {
		t.Fatalf("holding = %v @ %v, want 5 @ 100", q, avg)
	}
	var n int64
	f.db.Model(&models.Transaction{}).Where("id = ?", buy.ID).Count(&n)
	if n != 1 {
		t.Fatal("buy was deleted")
	}
	if p := f.pnl(t, sell.ID); !near(p.Profit, 250) {
		t.Fatalf("pnl = %+v", p)
	}
}

// 거래 없이 직접 넣은 보유도 바탕으로 남는다
func TestDeleteSellOnSeededHolding(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.db.Create(&models.Holding{AccountID: f.acc.ID, AssetID: f.asset.ID, Quantity: 10, AveragePrice: 100})
	sell := f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 5)
	f.trade(t, models.TransactionTypeBuy, "2026-03-05", 200, 5)

	if err := f.svc.DeleteTransaction(sell.ID); err != nil {
		t.Fatal(err)
	}
	if q, avg, _ := f.holding(t); !near(q, 15) || !near(avg, 2000.0/15) {
		t.Fatalf("holding = %v @ %v, want 15 @ 133.33", q, avg)
	}
}

// 원화 계좌에서 판 미국 주식의 실현손익은 달러
func TestSellCurrencyFromTicker(t *testing.T) {
	f := newTxFixture(t, "KRW", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 5)
	if p := f.pnl(t, sell.ID); p.Currency != "USD" {
		t.Fatalf("currency = %q, want USD", p.Currency)
	}
}

// 소수 수량: 0.7+0.1 을 0.8 로 팔 수 있고, 0.1+0.2 를 0.3 으로 다 팔면 보유가 남지 않는다
func TestSellFractionalQuantity(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 0.7)
	f.trade(t, models.TransactionTypeBuy, "2026-01-06", 100, 0.1)
	f.trade(t, models.TransactionTypeSell, "2026-01-07", 100, 0.8)
	if _, _, ok := f.holding(t); ok {
		t.Fatal("holding left after selling all")
	}
	f.trade(t, models.TransactionTypeBuy, "2026-02-05", 100, 0.1)
	f.trade(t, models.TransactionTypeBuy, "2026-02-06", 100, 0.2)
	f.trade(t, models.TransactionTypeSell, "2026-02-07", 100, 0.3)
	if q, _, ok := f.holding(t); ok {
		t.Fatalf("holding left after selling all: %v", q)
	}
}

// 고칠 때 종류가 매수·매도가 아니면 거절하고 아무것도 바꾸지 않는다
func TestUpdateTransactionRejectsBadType(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	buy := f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	for _, typ := range []models.TransactionType{"buy", ""} {
		if _, err := f.svc.UpdateTransaction(buy.ID, CreateTransactionRequest{Type: typ, Date: buy.Date, Price: 100, Quantity: 10}); err == nil {
			t.Fatalf("type %q: want error", typ)
		}
	}
	if q, avg, _ := f.holding(t); !near(q, 10) || !near(avg, 100) {
		t.Fatalf("holding = %v @ %v, want 10 @ 100", q, avg)
	}
}

// 지난 날짜로 넣은 매수는 뒤 매도의 평단가·실현손익과 지금 평단가를 다시 계산한다
func TestCreateBackdatedBuyRecomputesLaterSell(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-03-05", 150, 5)
	f.trade(t, models.TransactionTypeBuy, "2026-02-05", 200, 10)

	if q, avg, _ := f.holding(t); !near(q, 15) || !near(avg, 150) {
		t.Fatalf("holding = %v @ %v, want 15 @ 150", q, avg)
	}
	if p := f.pnl(t, sell.ID); !near(p.BuyAvgPrice, 150) || !near(p.Profit, 0) {
		t.Fatalf("pnl = %+v, want profit 0 at avg 150", p)
	}
}

// 엔화 종목의 실현손익은 엔화, 펀드는 원화
func TestSellCurrencyYenAndFund(t *testing.T) {
	for ticker, want := range map[string]string{"7203.T": "JPY", fundTickerPrefix + "K55101BT3418": "KRW"} {
		t.Run(want, func(t *testing.T) {
			f := newTxFixture(t, "USD", ticker)
			f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
			sell := f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 5)
			if p := f.pnl(t, sell.ID); p.Currency != want {
				t.Fatalf("%s currency = %q, want %s", ticker, p.Currency, want)
			}
		})
	}
}

// 실현손익이 없는 옛 매도도 매도 뒤 평단가로 되돌린다 — 최신 것부터 되돌려야 맞다 (두 매도 사이에 다른 값 매수)
func TestEditEarlierTradeWithLegacySells(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	second := f.trade(t, models.TransactionTypeBuy, "2026-02-05", 200, 10)
	s1 := f.trade(t, models.TransactionTypeSell, "2026-03-05", 250, 5)
	f.trade(t, models.TransactionTypeBuy, "2026-04-05", 300, 5)
	s2 := f.trade(t, models.TransactionTypeSell, "2026-05-05", 400, 4)
	f.db.Unscoped().Where("1 = 1").Delete(&models.RealizedPnL{}) // 실현손익 기록 전의 옛 매도

	if _, err := f.svc.UpdateTransaction(second.ID, CreateTransactionRequest{Type: second.Type, Date: second.Date, Price: 220, Quantity: 10}); err != nil {
		t.Fatal(err)
	}
	// 10@100 + 10@220 = 20@160 → 5 팔아 15@160 → 5@300 사서 20@195 → 4 팔아 16@195
	if q, avg, _ := f.holding(t); !near(q, 16) || !near(avg, 195) {
		t.Fatalf("holding = %v @ %v, want 16 @ 195", q, avg)
	}
	if p := f.pnl(t, s1.ID); !near(p.Profit, 450) {
		t.Fatalf("first sell pnl = %+v, want 450", p)
	}
	if p := f.pnl(t, s2.ID); !near(p.Profit, 820) {
		t.Fatalf("second sell pnl = %+v, want 820", p)
	}
}

// 다 판 매도에 실현손익도 없으면 평단가를 짐작하지 않고 오류
func TestEditBeforeLegacySellOutFails(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	buy := f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	f.trade(t, models.TransactionTypeSell, "2026-02-05", 150, 10)
	f.db.Unscoped().Where("1 = 1").Delete(&models.RealizedPnL{})
	if _, err := f.svc.UpdateTransaction(buy.ID, CreateTransactionRequest{Type: buy.Type, Date: buy.Date, Price: 120, Quantity: 10}); err == nil {
		t.Fatal("want error")
	}
}

// 예전 코드가 날짜 순서와 다르게 쌓은 기록 (뒤에 끼워 넣은 2월 매수가 3월 매도 뒤 보유에만 더해짐)도
// 고칠 때 매도를 기록된 평단가로 되돌려 1월 상태에서 다시 쌓는다
func TestEditOutOfOrderLegacyBackdatedBuy(t *testing.T) {
	f := newTxFixture(t, "USD", "AAPL")
	f.trade(t, models.TransactionTypeBuy, "2026-01-05", 100, 10)
	sell := f.trade(t, models.TransactionTypeSell, "2026-03-05", 150, 10) // 평단 100, 손익 +500
	feb := models.Transaction{AccountID: f.acc.ID, AssetID: f.asset.ID, Type: models.TransactionTypeBuy, Date: accDay("2026-02-05"), Price: 200, Quantity: 10}
	if err := f.db.Create(&feb).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&models.Holding{AccountID: f.acc.ID, AssetID: f.asset.ID, Quantity: 10, AveragePrice: 200}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateTransaction(feb.ID, CreateTransactionRequest{AccountID: f.acc.ID, AssetID: f.asset.ID, Type: models.TransactionTypeBuy, Date: feb.Date, Price: 200, Quantity: 10, Notes: "메모만"}); err != nil {
		t.Fatal(err)
	}
	qty, avg, _ := f.holding(t)
	p := f.pnl(t, sell.ID)
	if qty != 10 || avg != 150 || p.BuyAvgPrice != 150 || p.Profit != 0 {
		t.Fatalf("holding %.2f@%.2f, sell avg %.2f profit %.2f — want 10@150, avg 150, profit 0", qty, avg, p.BuyAvgPrice, p.Profit)
	}
}
