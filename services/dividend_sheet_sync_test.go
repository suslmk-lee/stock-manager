package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"stock-manager/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// fakeSheet: 탭별 값을 들고 있는 가짜 Sheets API (없는 탭은 진짜처럼 400 "Unable to parse range")
type fakeSheet struct {
	mu      sync.Mutex
	tabs    map[string][][]interface{}
	failPut func(rng string) bool
	puts    []string
}

func newFakeSheet(tabs ...string) *fakeSheet {
	f := &fakeSheet{tabs: map[string][][]interface{}{}}
	for _, tab := range tabs {
		header := []interface{}{"증권사", "계좌", "티커"}
		for m := 1; m <= 12; m++ {
			header = append(header, fmt.Sprintf("%d월", m))
		}
		rows := [][]interface{}{header}
		for _, tk := range []string{"SCHD", "AAPL"} {
			row := []interface{}{"NH", "일반", tk}
			for m := 1; m <= 12; m++ {
				row = append(row, 0.0)
			}
			rows = append(rows, row)
		}
		f.tabs[tab] = rows
	}
	return f
}

func (f *fakeSheet) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rng := strings.TrimPrefix(r.URL.Path, "/v4/spreadsheets/SHEET/values/")
	tab, cell, _ := strings.Cut(rng, "!")
	rows, ok := f.tabs[strings.Trim(tab, "'")]
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"error":{"code":400,"message":"Unable to parse range: %s","status":"INVALID_ARGUMENT"}}`, rng)
		return
	}
	if r.Method == http.MethodGet {
		json.NewEncoder(w).Encode(map[string]interface{}{"values": rows})
		return
	}
	if f.failPut != nil && f.failPut(rng) {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	var body struct{ Values [][]interface{} }
	json.NewDecoder(r.Body).Decode(&body)
	row, _ := strconv.Atoi(cell[1:])
	rows[row-1][int(cell[0]-'A')] = body.Values[0][0]
	f.puts = append(f.puts, rng)
	w.Write([]byte(`{}`))
}

// cell: 탭의 티커 줄 · 월 값
func (f *fakeSheet) cell(tab, ticker string, month int) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, row := range f.tabs[tab][1:] {
		if row[2] == ticker {
			return parseFloat(row[2+month])
		}
	}
	return -1
}

func newTestSheetsSync(t *testing.T, f *fakeSheet, worksheet string) *GoogleSheetsDividendSync {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &GoogleSheetsDividendSync{
		spreadsheetID: "SHEET", worksheet: worksheet, httpClient: srv.Client(), apiBase: srv.URL + "/v4/spreadsheets",
		accessToken: "tok", tokenExpiry: time.Now().Add(time.Hour),
	}
}

type dividendSheetFixture struct {
	db         *gorm.DB
	acc        models.Account
	schd, aapl models.Asset
}

func newDividendSheetFixture(t *testing.T) *dividendSheetFixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.Account{}, &models.Asset{}, &models.Dividend{}); err != nil {
		t.Fatal(err)
	}
	f := &dividendSheetFixture{db: db}
	f.acc = models.Account{Name: "일반", Broker: "NH", Currency: "USD"}
	f.schd = models.Asset{Ticker: "SCHD", Name: "SCHD", Type: models.AssetTypeETF}
	f.aapl = models.Asset{Ticker: "AAPL", Name: "Apple", Type: models.AssetTypeStock}
	for _, v := range []interface{}{&f.acc, &f.schd, &f.aapl} {
		if err := db.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	return f
}

// failCommitPool: 커밋만 실패시키는 연결 (커밋 직전까지는 그대로 동작, 실패하면 되돌린다)
type failCommitPool struct{ gorm.ConnPool }

func (p failCommitPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	tx, err := p.ConnPool.(*sql.DB).BeginTx(ctx, opts)
	return &failCommitTx{tx}, err
}

type failCommitTx struct{ *sql.Tx }

func (t *failCommitTx) Commit() error {
	t.Tx.Rollback()
	return errors.New("commit failed")
}

func (f *dividendSheetFixture) failingCommitDB(t *testing.T) *gorm.DB {
	sqlDB, _ := f.db.DB()
	db, err := gorm.Open(&sqlite.Dialector{Conn: failCommitPool{sqlDB}}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// 탭 이름이 연도(또는 비어 있음)면 지급일의 연도 탭에, 연도가 아니면 적은 탭에
func TestSheetsDeltaGoesToPaymentYearTab(t *testing.T) {
	fx := newDividendSheetFixture(t)
	sheet := newFakeSheet("2026", "2027", "배당")
	for _, ws := range []string{"2026", ""} {
		if err := newTestSheetsSync(t, sheet, ws).ApplyDelta(fx.acc, fx.schd, day(2027, 1, 15), 10); err != nil {
			t.Fatal(err)
		}
	}
	if sheet.cell("2027", "SCHD", 1) != 20 || sheet.cell("2026", "SCHD", 1) != 0 {
		t.Fatalf("2027년 1월 배당은 2027 탭에: 2027=%v 2026=%v", sheet.cell("2027", "SCHD", 1), sheet.cell("2026", "SCHD", 1))
	}
	if err := newTestSheetsSync(t, sheet, "배당").ApplyDelta(fx.acc, fx.schd, day(2025, 3, 2), 5); err != nil {
		t.Fatal(err)
	}
	if sheet.cell("배당", "SCHD", 3) != 5 {
		t.Fatal("연도가 아닌 탭 이름은 그대로 써야 한다")
	}
}

// 그 해 탭이 아직 없으면 줄이 없을 때처럼 배당은 저장하고 안내만 한다
func TestCreateDividendMissingYearTab(t *testing.T) {
	fx := newDividendSheetFixture(t)
	sheet := newFakeSheet("2026")
	s := &DividendService{db: fx.db, sheetsSync: newTestSheetsSync(t, sheet, "2026")}
	d, err := s.CreateDividend(CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2027, 1, 15), Amount: 10, IsReceived: true})
	if err != nil {
		t.Fatalf("없는 탭 때문에 저장이 실패하면 안 된다: %v", err)
	}
	if !strings.Contains(d.SheetNote, "2027 탭이 없어") {
		t.Fatalf("안내 문구: %q", d.SheetNote)
	}
	var n int64
	fx.db.Model(&models.Dividend{}).Count(&n)
	if n != 1 || sheet.cell("2026", "SCHD", 1) != 0 {
		t.Fatalf("배당 %d건, 2026 탭 %v", n, sheet.cell("2026", "SCHD", 1))
	}
}

// DB 커밋이 실패하면 이미 쓴 시트 칸을 되돌린다 (추가·삭제)
func TestDividendSheetUndoOnCommitFailure(t *testing.T) {
	fx := newDividendSheetFixture(t)
	sheet := newFakeSheet("2026")
	gs := newTestSheetsSync(t, sheet, "2026")
	failing := &DividendService{db: fx.failingCommitDB(t), sheetsSync: gs}
	req := CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 10), Amount: 10, IsReceived: true}

	if _, err := failing.CreateDividend(req); err == nil {
		t.Fatal("커밋 실패는 오류여야 한다")
	}
	if got := sheet.cell("2026", "SCHD", 5); got != 0 {
		t.Fatalf("추가 실패 뒤 시트 = %v, want 0", got)
	}

	d, err := (&DividendService{db: fx.db, sheetsSync: gs}).CreateDividend(req)
	if err != nil || sheet.cell("2026", "SCHD", 5) != 10 {
		t.Fatalf("정상 추가: %v / %v", err, sheet.cell("2026", "SCHD", 5))
	}
	if err := failing.DeleteDividend(d.ID); err == nil {
		t.Fatal("커밋 실패는 오류여야 한다")
	}
	if got := sheet.cell("2026", "SCHD", 5); got != 10 {
		t.Fatalf("삭제 실패 뒤 시트 = %v, want 10", got)
	}
}

// 수정: 시트 칸·금액이 그대로면 시트를 건드리지 않고, 새 칸 쓰기가 실패하면 뺀 옛 금액을 되돌린다. 추가와 같은 검사를 한다.
func TestUpdateDividendSheet(t *testing.T) {
	fx := newDividendSheetFixture(t)
	sheet := newFakeSheet("2026")
	s := &DividendService{db: fx.db, sheetsSync: newTestSheetsSync(t, sheet, "2026")}
	d, err := s.CreateDividend(CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 10), Amount: 10, Tax: 1.5, IsReceived: true})
	if err != nil {
		t.Fatal(err)
	}
	puts := len(sheet.puts)

	// 날짜(같은 달)·세금·메모만 바꾸면 시트는 그대로
	if _, err := s.UpdateDividend(d.ID, CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 20), Amount: 10, Tax: 2, Notes: "메모", IsReceived: true}); err != nil {
		t.Fatal(err)
	}
	if len(sheet.puts) != puts {
		t.Fatalf("시트 칸이 그대로인데 %d번 썼다", len(sheet.puts)-puts)
	}

	// 다른 종목으로 바꾸다 새 칸 쓰기가 실패하면 옛 칸을 되돌린다
	sheet.failPut = func(rng string) bool { return rng == "'2026'!H3" } // AAPL 5월
	if _, err := s.UpdateDividend(d.ID, CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.aapl.ID, Date: day(2026, 5, 20), Amount: 10, IsReceived: true}); err == nil {
		t.Fatal("시트 쓰기 실패는 오류여야 한다")
	}
	if got := sheet.cell("2026", "SCHD", 5); got != 10 {
		t.Fatalf("옛 칸 = %v, want 10 (되돌려야 한다)", got)
	}
	var saved models.Dividend
	fx.db.First(&saved, d.ID)
	if saved.AssetID != fx.schd.ID {
		t.Fatal("DB 도 그대로여야 한다")
	}

	// 추가와 같은 검사
	sheet.failPut = nil
	for _, bad := range []CreateDividendRequest{
		{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 20), Amount: 0},
		{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 20), Amount: 10, Tax: -1},
	} {
		if _, err := s.UpdateDividend(d.ID, bad); err == nil {
			t.Fatalf("잘못된 값을 받았다: %+v", bad)
		}
	}
	if sheet.cell("2026", "SCHD", 5) != 10 {
		t.Fatal("검사에 걸리면 시트도 그대로")
	}
	upd, err := s.UpdateDividend(d.ID, CreateDividendRequest{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 20), Amount: 12})
	if err != nil || upd.Currency != "USD" || sheet.cell("2026", "SCHD", 5) != 12 {
		t.Fatalf("통화를 비우면 계좌 통화: %+v %v / 시트 %v", upd, err, sheet.cell("2026", "SCHD", 5))
	}
}

// 월별 배당 그래프: 받은 배당만, 세후(기록 금액 − 세금)
func TestMonthlyDividendsNetReceived(t *testing.T) {
	fx := newDividendSheetFixture(t)
	fx.db.Create(&models.Dividend{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 10), Amount: 10, Tax: 1.5, Currency: "USD", IsReceived: true})
	fx.db.Create(&models.Dividend{AccountID: fx.acc.ID, AssetID: fx.schd.ID, Date: day(2026, 5, 20), Amount: 99, Currency: "USD", IsReceived: false})
	fx.db.Create(&models.Dividend{AccountID: fx.acc.ID, AssetID: fx.aapl.ID, Date: day(2026, 5, 25), Amount: 1000, Tax: 154, Currency: "KRW", IsReceived: true})
	s := &DividendService{db: fx.db}
	for _, get := range []func() ([]MonthlyDividend, error){
		func() ([]MonthlyDividend, error) { return s.GetMonthlyDividends(day(2026, 1, 1), day(2026, 12, 31)) },
		func() ([]MonthlyDividend, error) {
			return s.GetMonthlyDividendsByAccount(fx.acc.ID, day(2026, 1, 1), day(2026, 12, 31))
		},
	} {
		res, err := get()
		if err != nil || len(res) != 1 || res[0].TotalUSD != 8.5 || res[0].TotalKRW != 846 || res[0].Count != 2 {
			t.Fatalf("%+v %v", res, err)
		}
	}
}

// .env 를 다른 PC 로 옮겨 키 경로가 없으면 설정 폴더(StockManager)에서 같은 이름의 파일을 찾는다
func TestCredentialFileFallsBackToConfigDir(t *testing.T) {
	dir := t.TempDir()
	prev := sheetsConfigDir
	sheetsConfigDir = func() (string, error) { return dir, nil }
	t.Cleanup(func() { sheetsConfigDir = prev })
	key := filepath.Join(dir, "sa.json")
	if err := os.WriteFile(key, []byte(`{"client_email":"bot@example.iam.gserviceaccount.com","private_key":"k"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOGLE_SHEETS_CREDENTIALS_JSON", "")
	for _, p := range []string{"sa.json", "/Users/someone-else/keys/sa.json", `C:\Users\me\keys\sa.json`, key} {
		t.Setenv("GOOGLE_SHEETS_CREDENTIALS_FILE", p)
		if c, err := loadGoogleServiceAccountCredential(); err != nil || c.ClientEmail != "bot@example.iam.gserviceaccount.com" {
			t.Fatalf("%s: %+v %v", p, c, err)
		}
	}
	t.Setenv("GOOGLE_SHEETS_CREDENTIALS_FILE", "/nowhere/other.json")
	if _, err := loadGoogleServiceAccountCredential(); err == nil {
		t.Fatal("어디에도 없으면 오류")
	}
}
