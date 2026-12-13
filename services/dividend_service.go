package services

import (
	"errors"
	"fmt"
	"stock-manager/database"
	"stock-manager/models"
	"time"

	"gorm.io/gorm"
)

func monthlyDividendQuery(withAccount bool) string {
	var yearExpr, monthExpr, groupExpr string

	if database.IsPostgres() {
		yearExpr = "EXTRACT(YEAR FROM date)::int"
		monthExpr = "EXTRACT(MONTH FROM date)::int"
		groupExpr = "EXTRACT(YEAR FROM date), EXTRACT(MONTH FROM date)"
	} else {
		yearExpr = "CAST(strftime('%Y', date) AS INTEGER)"
		monthExpr = "CAST(strftime('%m', date) AS INTEGER)"
		groupExpr = "strftime('%Y-%m', date)"
	}

	accountFilter := ""
	if withAccount {
		accountFilter = "account_id = ? AND "
	}

	// 받은 배당만, 세후(기록 금액 − 세금) — 대시보드 요약·예수금과 같은 기준
	return fmt.Sprintf(`
		SELECT 
			%s as year,
			%s as month,
			SUM(CASE WHEN currency = 'USD' THEN amount - tax ELSE 0 END) as total_usd,
			SUM(CASE WHEN currency = 'KRW' THEN amount - tax ELSE 0 END) as total_krw,
			COUNT(*) as count
		FROM dividends
		WHERE %sdate BETWEEN ? AND ?
		AND is_received = true
		AND deleted_at IS NULL
		GROUP BY %s
		ORDER BY year, month
	`, yearExpr, monthExpr, accountFilter, groupExpr)
}

type DividendService struct {
	db         *gorm.DB
	sheetsSync *GoogleSheetsDividendSync
}

func NewDividendService() *DividendService {
	sheetsSync, err := NewGoogleSheetsDividendSyncFromEnv()
	if err != nil {
		fmt.Printf("[GSYNC][INIT] disabled: %v\n", err)
	} else if sheetsSync != nil {
		fmt.Printf("[GSYNC][INIT] enabled\n")
	}

	return &DividendService{
		db:         database.GetDB(),
		sheetsSync: sheetsSync,
	}
}

type CreateDividendRequest struct {
	AccountID  uint
	AssetID    uint
	Date       time.Time
	Amount     float64
	Currency   string
	Tax        float64
	IsReceived bool
	Notes      string
}

type MonthlyDividend struct {
	Year     int     `json:"year"`
	Month    int     `json:"month"`
	TotalUSD float64 `json:"total_usd"`
	TotalKRW float64 `json:"total_krw"`
	Count    int64   `json:"count"`
	Label    string  `json:"label"`
}

type DividendStats struct {
	TotalDividendsUSD float64 `json:"total_dividends_usd"`
	TotalDividendsKRW float64 `json:"total_dividends_krw"`
	TotalTaxUSD       float64 `json:"total_tax_usd"`
	TotalTaxKRW       float64 `json:"total_tax_krw"`
	ReceivedCount     int64   `json:"received_count"`
	PendingCount      int64   `json:"pending_count"`
}

// validateDividendRequest: 추가·수정이 같은 규칙 (통화를 비우면 계좌 통화)
func validateDividendRequest(req *CreateDividendRequest, account models.Account) error {
	if req.Amount <= 0 {
		return errors.New("dividend amount must be greater than 0")
	}
	if req.Tax < 0 {
		return errors.New("tax cannot be negative")
	}
	if req.Currency == "" {
		req.Currency = account.Currency
	}
	return nil
}

func (s *DividendService) CreateDividend(req CreateDividendRequest) (*models.Dividend, error) {
	var account models.Account
	if err := s.db.First(&account, req.AccountID).Error; err != nil {
		return nil, fmt.Errorf("account not found: %w", err)
	}

	var asset models.Asset
	if err := s.db.First(&asset, req.AssetID).Error; err != nil {
		return nil, fmt.Errorf("asset not found: %w", err)
	}

	if err := validateDividendRequest(&req, account); err != nil {
		return nil, err
	}

	dividend := &models.Dividend{
		AccountID:  req.AccountID,
		AssetID:    req.AssetID,
		Date:       req.Date,
		Amount:     req.Amount,
		Currency:   req.Currency,
		Tax:        req.Tax,
		IsReceived: req.IsReceived,
		Notes:      req.Notes,
	}

	tx := s.db.Begin()
	if err := tx.Create(dividend).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to create dividend: %w", err)
	}

	note, err := s.syncDividendDelta(account, asset, req.Date, req.Amount, "create")
	if err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("[GSYNC] %w", err)
	}

	if err := tx.Commit().Error; err != nil {
		s.undoSheetDelta(account, asset, req.Date, -req.Amount, "create-undo")
		return nil, fmt.Errorf("failed to create dividend: %w", err)
	}
	dividend.SheetNote = note
	return dividend, nil
}

func (s *DividendService) GetDividendsByAccount(accountID uint) ([]models.Dividend, error) {
	var dividends []models.Dividend
	err := s.db.Where("account_id = ?", accountID).
		// 소프트삭제된 자산도 표시 (과거 배당 내역의 종목명 유지)
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Order("date DESC, created_at DESC").
		Find(&dividends).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get dividends: %w", err)
	}

	return dividends, nil
}

// GetAllDividends 는 전 계좌의 배당 내역을 반환한다 (종합 손익 집계용).
func (s *DividendService) GetAllDividends() ([]models.Dividend, error) {
	var dividends []models.Dividend
	err := s.db.
		// 소프트삭제된 자산도 표시 (과거 배당 내역의 종목명 유지)
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Order("date DESC, created_at DESC").
		Find(&dividends).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get dividends: %w", err)
	}

	return dividends, nil
}

func (s *DividendService) GetDividendsByAsset(assetID uint) ([]models.Dividend, error) {
	var dividends []models.Dividend
	err := s.db.Where("asset_id = ?", assetID).
		Preload("Account").
		Order("date DESC, created_at DESC").
		Find(&dividends).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get dividends: %w", err)
	}

	return dividends, nil
}

func (s *DividendService) GetMonthlyDividends(startDate, endDate time.Time) ([]MonthlyDividend, error) {
	var results []MonthlyDividend

	query := monthlyDividendQuery(false)
	rows, err := s.db.Raw(query, startDate, endDate).Rows()

	if err != nil {
		return nil, fmt.Errorf("failed to get monthly dividends: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var md MonthlyDividend

		if err := rows.Scan(&md.Year, &md.Month, &md.TotalUSD, &md.TotalKRW, &md.Count); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		md.Label = fmt.Sprintf("%d-%02d", md.Year, md.Month)
		results = append(results, md)
	}

	return results, nil
}

func (s *DividendService) GetMonthlyDividendsByAccount(accountID uint, startDate, endDate time.Time) ([]MonthlyDividend, error) {
	var results []MonthlyDividend

	query := monthlyDividendQuery(true)
	rows, err := s.db.Raw(query, accountID, startDate, endDate).Rows()

	if err != nil {
		return nil, fmt.Errorf("failed to get monthly dividends: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var md MonthlyDividend

		if err := rows.Scan(&md.Year, &md.Month, &md.TotalUSD, &md.TotalKRW, &md.Count); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		md.Label = fmt.Sprintf("%d-%02d", md.Year, md.Month)
		results = append(results, md)
	}

	return results, nil
}

func (s *DividendService) GetDividendStats() (*DividendStats, error) {
	var stats DividendStats

	var totalAmountUSD, totalAmountKRW, totalTaxUSD, totalTaxKRW float64
	var receivedCount, pendingCount int64

	// USD 배당금 및 세금
	s.db.Model(&models.Dividend{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("currency = ?", "USD").
		Scan(&totalAmountUSD)

	s.db.Model(&models.Dividend{}).
		Select("COALESCE(SUM(tax), 0)").
		Where("currency = ?", "USD").
		Scan(&totalTaxUSD)

	// KRW 배당금 및 세금
	s.db.Model(&models.Dividend{}).
		Select("COALESCE(SUM(amount), 0)").
		Where("currency = ?", "KRW").
		Scan(&totalAmountKRW)

	s.db.Model(&models.Dividend{}).
		Select("COALESCE(SUM(tax), 0)").
		Where("currency = ?", "KRW").
		Scan(&totalTaxKRW)

	// 건수
	s.db.Model(&models.Dividend{}).Where("is_received = ?", true).Count(&receivedCount)
	s.db.Model(&models.Dividend{}).Where("is_received = ?", false).Count(&pendingCount)

	stats.TotalDividendsUSD = totalAmountUSD
	stats.TotalDividendsKRW = totalAmountKRW
	stats.TotalTaxUSD = totalTaxUSD
	stats.TotalTaxKRW = totalTaxKRW
	stats.ReceivedCount = receivedCount
	stats.PendingCount = pendingCount

	return &stats, nil
}

func (s *DividendService) UpdateDividend(id uint, req CreateDividendRequest) (*models.Dividend, error) {
	var dividend models.Dividend
	if err := s.db.First(&dividend, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("dividend not found")
		}
		return nil, fmt.Errorf("failed to find dividend: %w", err)
	}

	// 기존 배당 정보(시트 역보정용)
	oldDividend := dividend
	var oldAccount models.Account
	oldAccountFound := s.db.First(&oldAccount, oldDividend.AccountID).Error == nil
	var oldAsset models.Asset
	oldAssetFound := s.db.First(&oldAsset, oldDividend.AssetID).Error == nil

	// 계좌 존재 확인
	var account models.Account
	if err := s.db.First(&account, req.AccountID).Error; err != nil {
		return nil, errors.New("account not found")
	}

	// 자산 존재 확인
	var asset models.Asset
	if err := s.db.First(&asset, req.AssetID).Error; err != nil {
		return nil, errors.New("asset not found")
	}

	if err := validateDividendRequest(&req, account); err != nil {
		return nil, err
	}

	// 배당금 정보 업데이트
	dividend.AccountID = req.AccountID
	dividend.AssetID = req.AssetID
	dividend.Date = req.Date
	dividend.Amount = req.Amount
	dividend.Currency = req.Currency
	dividend.Tax = req.Tax
	dividend.IsReceived = req.IsReceived
	dividend.Notes = req.Notes

	tx := s.db.Begin()
	if err := tx.Save(&dividend).Error; err != nil {
		tx.Rollback()
		return nil, fmt.Errorf("failed to update dividend: %w", err)
	}

	// 시트 칸(계좌·종목·연월)과 금액(세전 — 시트에 쓰는 값)이 그대로면 시트는 건드리지 않는다
	sheetSame := oldDividend.AccountID == req.AccountID && oldDividend.AssetID == req.AssetID && oldDividend.Amount == req.Amount &&
		oldDividend.Date.Year() == req.Date.Year() && oldDividend.Date.Month() == req.Date.Month()
	reverted := false
	note := ""
	if !sheetSame {
		// 기존 반영분 차감 후, 신규 반영분 가산
		if oldAccountFound && oldAssetFound {
			if _, err := s.syncDividendDelta(oldAccount, oldAsset, oldDividend.Date, -oldDividend.Amount, "update-revert"); err != nil {
				tx.Rollback()
				return nil, fmt.Errorf("[GSYNC] %w", err)
			}
			reverted = true
		}
		var err error
		if note, err = s.syncDividendDelta(account, asset, req.Date, req.Amount, "update-apply"); err != nil {
			tx.Rollback()
			if reverted {
				s.undoSheetDelta(oldAccount, oldAsset, oldDividend.Date, oldDividend.Amount, "update-undo")
			}
			return nil, fmt.Errorf("[GSYNC] %w", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		if !sheetSame {
			s.undoSheetDelta(account, asset, req.Date, -req.Amount, "update-undo")
			if reverted {
				s.undoSheetDelta(oldAccount, oldAsset, oldDividend.Date, oldDividend.Amount, "update-undo")
			}
		}
		return nil, fmt.Errorf("failed to update dividend: %w", err)
	}
	dividend.SheetNote = note
	return &dividend, nil
}

func (s *DividendService) DeleteDividend(id uint) error {
	var dividend models.Dividend
	if err := s.db.First(&dividend, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("dividend not found")
		}
		return fmt.Errorf("failed to find dividend: %w", err)
	}

	var account models.Account
	accountFound := s.db.First(&account, dividend.AccountID).Error == nil
	var asset models.Asset
	assetFound := s.db.First(&asset, dividend.AssetID).Error == nil

	tx := s.db.Begin()
	result := tx.Delete(&models.Dividend{}, id)
	if result.Error != nil {
		tx.Rollback()
		return fmt.Errorf("failed to delete dividend: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		tx.Rollback()
		return errors.New("dividend not found")
	}

	synced := accountFound && assetFound
	if synced {
		if _, err := s.syncDividendDelta(account, asset, dividend.Date, -dividend.Amount, "delete"); err != nil {
			tx.Rollback()
			return fmt.Errorf("[GSYNC] %w", err)
		}
	}

	if err := tx.Commit().Error; err != nil {
		if synced {
			s.undoSheetDelta(account, asset, dividend.Date, dividend.Amount, "delete-undo")
		}
		return fmt.Errorf("failed to delete dividend: %w", err)
	}
	return nil
}

// undoSheetDelta: DB 에 저장하지 못해 이미 시트에 쓴 만큼 되돌린다 (실패하면 syncDividendDelta 가 [GSYNC][FAIL] 로그를 남긴다 — 시트를 손으로 고쳐야 함)
func (s *DividendService) undoSheetDelta(account models.Account, asset models.Asset, date time.Time, delta float64, action string) {
	_, _ = s.syncDividendDelta(account, asset, date, delta, action)
}

// syncDividendDelta: 배당 금액 변화를 구글 시트에 반영한다. 시트에 그 종목 줄이 없으면 막지 않고 안내 문구만 돌려준다
// (배당 기록은 하고 시트에만 넣지 않음). 그 밖의 실패(연결·권한·여러 줄 중 못 고름)는 오류 — 기록도 되돌린다.
func (s *DividendService) syncDividendDelta(account models.Account, asset models.Asset, date time.Time, delta float64, action string) (string, error) {
	if delta == 0 {
		return "", nil
	}

	if s.sheetsSync == nil {
		sync, err := NewGoogleSheetsDividendSyncFromEnv()
		if err != nil {
			if envBool("GOOGLE_SHEETS_ENABLED") {
				fmt.Printf("[GSYNC][INIT][FAIL] action=%s err=%v\n", action, err)
				return "", fmt.Errorf("Google Sheets 연동 초기화 실패: %v", err)
			}
			return "", nil
		}
		if sync == nil {
			return "", nil
		}
		s.sheetsSync = sync
	}

	if err := s.sheetsSync.ApplyDelta(account, asset, date, delta); err != nil {
		if errors.Is(err, ErrSheetTabNotFound) {
			tab := s.sheetsSync.tabFor(date)
			fmt.Printf("[GSYNC][SKIP] action=%s account=%s ticker=%s — 시트에 %s 탭 없음\n", action, account.Name, asset.Ticker, tab)
			return fmt.Sprintf("구글 시트에 %s 탭이 없어 시트에는 반영하지 않았습니다. 시트에 %s 탭을 만들면 다음 기록부터 반영됩니다.", tab, tab), nil
		}
		if errors.Is(err, ErrSheetRowNotFound) {
			fmt.Printf("[GSYNC][SKIP] action=%s account=%s ticker=%s — 시트에 줄 없음\n", action, account.Name, asset.Ticker)
			return fmt.Sprintf("구글 시트에 %s 줄이 없어 시트에는 반영하지 않았습니다. 시트에 이 종목 줄을 추가하면 다음 기록부터 반영됩니다.", asset.Ticker), nil
		}
		fmt.Printf("[GSYNC][FAIL] action=%s account=%s ticker=%s amount=%.4f date=%s err=%v\n",
			action,
			account.Name,
			asset.Ticker,
			delta,
			date.Format("2006-01-02"),
			err,
		)
		return "", fmt.Errorf("Google Sheets 동기화 실패 (%s/%s): %v", account.Name, asset.Ticker, err)
	}

	if envBool("GOOGLE_SHEETS_DEBUG") {
		fmt.Printf("[GSYNC][OK] action=%s account=%s ticker=%s amount=%.4f date=%s\n",
			action,
			account.Name,
			asset.Ticker,
			delta,
			date.Format("2006-01-02"),
		)
	}
	return "", nil
}
