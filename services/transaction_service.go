package services

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"stock-manager/database"
	"stock-manager/models"
	"time"

	"gorm.io/gorm"
)

type TransactionService struct {
	db *gorm.DB
}

func NewTransactionService() *TransactionService {
	return &TransactionService{
		db: database.GetDB(),
	}
}

// NewTransactionServiceWithDB 는 지정한 DB 로 동작하는 서비스를 만든다 (테스트·다른 서비스 조립용).
func NewTransactionServiceWithDB(db *gorm.DB) *TransactionService {
	return &TransactionService{db: db}
}

type CreateTransactionRequest struct {
	AccountID uint
	AssetID   uint
	Type      models.TransactionType
	Date      time.Time
	Price     float64
	Quantity  float64
	Fee       float64
	Notes     string
	PlanID    *uint // 주식 모으기 자동 기록일 때만
	// ContribPlanID: 부담금 배분 자동 기록일 때만
	ContribPlanID *uint
}

func (s *TransactionService) CreateTransaction(req CreateTransactionRequest) (*models.Transaction, error) {
	if req.Quantity <= 0 {
		return nil, errors.New("quantity must be greater than 0")
	}
	if req.Price <= 0 {
		return nil, errors.New("price must be greater than 0")
	}
	if req.Fee < 0 {
		return nil, errors.New("fee cannot be negative")
	}

	var account models.Account
	if err := s.db.First(&account, req.AccountID).Error; err != nil {
		return nil, fmt.Errorf("account not found: %w", err)
	}

	var asset models.Asset
	if err := s.db.First(&asset, req.AssetID).Error; err != nil {
		return nil, fmt.Errorf("asset not found: %w", err)
	}

	transaction := &models.Transaction{
		AccountID:     req.AccountID,
		AssetID:       req.AssetID,
		Type:          req.Type,
		Date:          req.Date,
		Price:         req.Price,
		Quantity:      req.Quantity,
		Fee:           req.Fee,
		Notes:         req.Notes,
		PlanID:        req.PlanID,
		ContribPlanID: req.ContribPlanID,
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(transaction).Error; err != nil {
			return fmt.Errorf("failed to create transaction: %w", err)
		}

		// 뒤 날짜 매매가 있으면 그 매도의 평단가·실현손익도 이 거래를 넣어 다시 계산한다
		var later int64
		if err := tx.Model(&models.Transaction{}).Where("account_id = ? AND asset_id = ? AND date > ?", req.AccountID, req.AssetID, req.Date).Count(&later).Error; err != nil {
			return fmt.Errorf("failed to query transactions: %w", err)
		}
		if later > 0 {
			return s.rewriteFrom(tx, nil, transaction)
		}
		return s.updateHolding(tx, req, transaction, marketCurrency(asset, account))
	})

	if err != nil {
		return nil, err
	}

	return transaction, nil
}

func (s *TransactionService) updateHolding(tx *gorm.DB, req CreateTransactionRequest, transaction *models.Transaction, currency string) error {
	var holding models.Holding
	err := tx.Where("account_id = ? AND asset_id = ?", req.AccountID, req.AssetID).First(&holding).Error

	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("failed to query holding: %w", err)
	}

	isNewHolding := errors.Is(err, gorm.ErrRecordNotFound)

	switch req.Type {
	case models.TransactionTypeBuy:
		return s.processBuy(tx, &holding, req, isNewHolding)
	case models.TransactionTypeSell:
		return s.processSell(tx, &holding, req, isNewHolding, transaction, currency)
	default:
		return fmt.Errorf("invalid transaction type: %s", req.Type)
	}
}

func (s *TransactionService) processBuy(tx *gorm.DB, holding *models.Holding, req CreateTransactionRequest, isNew bool) error {
	if isNew {
		holding.AccountID = req.AccountID
		holding.AssetID = req.AssetID
		holding.Quantity = req.Quantity
		holding.AveragePrice = (req.Price*req.Quantity + req.Fee) / req.Quantity

		if err := tx.Create(holding).Error; err != nil {
			return fmt.Errorf("failed to create holding: %w", err)
		}
	} else {
		totalCost := holding.AveragePrice * holding.Quantity
		newCost := req.Price*req.Quantity + req.Fee
		newQuantity := holding.Quantity + req.Quantity

		holding.AveragePrice = (totalCost + newCost) / newQuantity
		holding.Quantity = newQuantity

		if err := tx.Save(holding).Error; err != nil {
			return fmt.Errorf("failed to update holding: %w", err)
		}
	}

	return nil
}

func (s *TransactionService) processSell(tx *gorm.DB, holding *models.Holding, req CreateTransactionRequest, isNew bool, transaction *models.Transaction, currency string) error {
	if isNew {
		return errors.New("cannot sell asset that is not held")
	}

	if req.Quantity > holding.Quantity+1e-9 { // 소수 수량 합(0.7+0.1)의 부동소수 오차는 같은 수량으로 본다
		return fmt.Errorf("insufficient quantity: have %.4f, trying to sell %.4f", holding.Quantity, req.Quantity)
	}

	// 매도 시점의 평단가 기준으로 실현 손익 계산
	buyAvgPrice := holding.AveragePrice
	grossProfit := (req.Price - buyAvgPrice) * req.Quantity
	profit := grossProfit - req.Fee
	costBasis := buyAvgPrice * req.Quantity
	profitPercent := 0.0
	if costBasis > 0 {
		profitPercent = (profit / costBasis) * 100
	}

	pnl := &models.RealizedPnL{
		TransactionID: transaction.ID,
		AccountID:     req.AccountID,
		AssetID:       req.AssetID,
		Date:          req.Date,
		Quantity:      req.Quantity,
		BuyAvgPrice:   buyAvgPrice,
		SellPrice:     req.Price,
		Fee:           req.Fee,
		Profit:        profit,
		ProfitPercent: profitPercent,
		Currency:      currency,
		Notes:         req.Notes,
	}
	if err := tx.Create(pnl).Error; err != nil {
		return fmt.Errorf("failed to create realized pnl: %w", err)
	}

	holding.Quantity -= req.Quantity

	if holding.Quantity <= 1e-9 {
		if err := tx.Delete(holding).Error; err != nil {
			return fmt.Errorf("failed to delete holding: %w", err)
		}
	} else {
		if err := tx.Save(holding).Error; err != nil {
			return fmt.Errorf("failed to update holding: %w", err)
		}
	}

	return nil
}

func (s *TransactionService) GetTransactionsByAccount(accountID uint) ([]models.Transaction, error) {
	var transactions []models.Transaction
	err := s.db.Where("account_id = ?", accountID).
		// 소프트삭제된 자산도 표시 (과거 거래 내역의 종목명 유지)
		Preload("Asset", func(db *gorm.DB) *gorm.DB { return db.Unscoped() }).
		Order("date DESC").
		Find(&transactions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get transactions: %w", err)
	}

	return transactions, nil
}

func (s *TransactionService) GetTransactionsByAsset(assetID uint) ([]models.Transaction, error) {
	var transactions []models.Transaction
	err := s.db.Where("asset_id = ?", assetID).
		Preload("Account").
		Order("date DESC").
		Find(&transactions).Error

	if err != nil {
		return nil, fmt.Errorf("failed to get transactions: %w", err)
	}

	return transactions, nil
}

// marketCurrency 는 티커(우선, 엔화 .T · 펀드 원화 등 그 종목 통화)와 계좌 통화로 실현손익 통화를 결정한다.
func marketCurrency(asset models.Asset, account models.Account) string {
	if asset.Ticker == "" && account.Currency != "" {
		return account.Currency
	}
	return tickerCurrency(asset.Ticker)
}

// reverseTxEffect 는 현재 (qty, totalCost) 에서 거래 1건의 효과를 되돌린다 (최신 것부터 불러야 한다).
// 보유가 거래 없이 직접 시드된 경우에도 안전하도록 0부터 재생하지 않고 현재 상태에서 증분으로 보정한다.
// 여러 건을 되돌리는 중간값은 음수일 수 있어 0 으로 자르지 않는다 (rewriteFrom 이 끝에서 자른다).
func (s *TransactionService) reverseTxEffect(tx *gorm.DB, txn *models.Transaction, qty, totalCost float64) (float64, float64, error) {
	switch txn.Type {
	case models.TransactionTypeBuy:
		qty -= txn.Quantity
		totalCost -= txn.Price*txn.Quantity + txn.Fee
	case models.TransactionTypeSell:
		// 기록된 실현손익의 평단가로 되돌린다 (더하기라 순서와 상관없이 정확 — 예전에 날짜 순서와 다르게 쌓인 기록도).
		// 실현손익이 없는 옛 매도만, 매도는 평단가를 바꾸지 않으므로 지금 평단가로
		var pnl models.RealizedPnL
		pErr := tx.Where("transaction_id = ?", txn.ID).First(&pnl).Error
		if pErr != nil && !errors.Is(pErr, gorm.ErrRecordNotFound) {
			return 0, 0, fmt.Errorf("failed to query realized pnl: %w", pErr)
		}
		buyAvg := pnl.BuyAvgPrice
		if pErr != nil {
			if qty <= 1e-9 {
				return 0, 0, fmt.Errorf("매도(%s)를 되돌릴 평단가를 알 수 없습니다", dayString(txn.Date))
			}
			buyAvg = totalCost / qty
		}
		qty += txn.Quantity
		totalCost += buyAvg * txn.Quantity
		// 기존 실현손익 하드 삭제 (uniqueIndex + soft delete 충돌 방지)
		if err := tx.Unscoped().Where("transaction_id = ?", txn.ID).Delete(&models.RealizedPnL{}).Error; err != nil {
			return 0, 0, fmt.Errorf("failed to clear realized pnl: %w", err)
		}
	}
	return qty, totalCost, nil
}

// rewriteFrom 은 old 거래를 upd 로 고치거나 (upd 가 nil 이면 지우고, old 가 nil 이면 방금 넣은 upd 를 더하고)
// 같은 계좌·종목의 그 날짜 이후 거래를 다시 쌓는다. 오늘 보유에서 그 날짜 이후 거래를 최신 것부터 되돌린 뒤
// (날짜, id) 순으로 다시 적용해, 뒤 매도의 평단가·실현손익도 다시 계산한다.
// 다시 쌓다가 매도 수량이 모자라면 오류 — 호출한 트랜잭션 전체가 취소된다.
func (s *TransactionService) rewriteFrom(tx *gorm.DB, old, upd *models.Transaction) error {
	ref := old
	if ref == nil {
		ref = upd
	}
	var account models.Account
	if err := tx.Unscoped().First(&account, ref.AccountID).Error; err != nil {
		return fmt.Errorf("account not found: %w", err)
	}
	var asset models.Asset
	if err := tx.Unscoped().First(&asset, ref.AssetID).Error; err != nil {
		return fmt.Errorf("asset not found: %w", err)
	}
	var holding models.Holding
	hErr := tx.Where("account_id = ? AND asset_id = ?", ref.AccountID, ref.AssetID).First(&holding).Error
	if hErr != nil && !errors.Is(hErr, gorm.ErrRecordNotFound) {
		return fmt.Errorf("failed to query holding: %w", hErr)
	}
	qty, totalCost := holding.Quantity, holding.AveragePrice*holding.Quantity

	from := ref.Date
	if upd != nil && upd.Date.Before(from) {
		from = upd.Date
	}
	var all []models.Transaction
	if err := tx.Where("account_id = ? AND asset_id = ?", ref.AccountID, ref.AssetID).Find(&all).Error; err != nil {
		return fmt.Errorf("failed to query transactions: %w", err)
	}
	sort.SliceStable(all, func(i, j int) bool { return txBefore(all[j], all[i]) }) // 최신 것부터
	var redo []models.Transaction
	for i := range all {
		t := all[i]
		if t.Date.Before(from) {
			continue
		}
		if old == nil && t.ID == upd.ID { // 방금 넣은 거래는 아직 보유에 없다
			redo = append(redo, t)
			continue
		}
		var err error
		if qty, totalCost, err = s.reverseTxEffect(tx, &t, qty, totalCost); err != nil {
			return err
		}
		switch {
		case old == nil || t.ID != old.ID:
			redo = append(redo, t)
		case upd != nil:
			redo = append(redo, *upd)
		}
	}
	if qty <= 1e-9 {
		qty, totalCost = 0, 0
	}
	totalCost = math.Max(totalCost, 0)

	switch {
	case upd == nil:
		if err := tx.Delete(old).Error; err != nil {
			return fmt.Errorf("failed to delete transaction: %w", err)
		}
	case old != nil:
		if err := tx.Save(upd).Error; err != nil {
			return fmt.Errorf("failed to update transaction: %w", err)
		}
	}

	sort.SliceStable(redo, func(i, j int) bool { return txBefore(redo[i], redo[j]) })
	currency := marketCurrency(asset, account)
	for i := range redo {
		avg := 0.0
		if qty > 0 {
			avg = totalCost / qty
		}
		if err := s.applyTxEffect(tx, &redo[i], &qty, &totalCost, avg, currency); err != nil {
			return err
		}
	}
	return s.persistHolding(tx, ref.AccountID, ref.AssetID, qty, totalCost)
}

// txBefore: (날짜, id) 순서
func txBefore(a, b models.Transaction) bool {
	if !a.Date.Equal(b.Date) {
		return a.Date.Before(b.Date)
	}
	return a.ID < b.ID
}

// persistHolding 은 최종 (qty, totalCost) 로 보유를 갱신/생성/삭제한다.
func (s *TransactionService) persistHolding(tx *gorm.DB, accountID, assetID uint, qty, totalCost float64) error {
	var holding models.Holding
	hErr := tx.Where("account_id = ? AND asset_id = ?", accountID, assetID).First(&holding).Error
	hasHolding := hErr == nil
	if hErr != nil && !errors.Is(hErr, gorm.ErrRecordNotFound) {
		return fmt.Errorf("failed to query holding: %w", hErr)
	}

	if qty <= 1e-9 {
		if hasHolding {
			if err := tx.Delete(&holding).Error; err != nil {
				return fmt.Errorf("failed to delete holding: %w", err)
			}
		}
		return nil
	}

	avg := totalCost / qty
	if avg < 0 {
		avg = 0
	}
	if hasHolding {
		holding.Quantity = qty
		holding.AveragePrice = avg
		if err := tx.Save(&holding).Error; err != nil {
			return fmt.Errorf("failed to update holding: %w", err)
		}
		return nil
	}
	holding = models.Holding{AccountID: accountID, AssetID: assetID, Quantity: qty, AveragePrice: avg}
	if err := tx.Create(&holding).Error; err != nil {
		return fmt.Errorf("failed to create holding: %w", err)
	}
	return nil
}

// UpdateTransaction 은 거래 내용을 수정하고 그 날짜 이후의 보유/실현손익을 다시 계산한다.
// 계좌/자산은 변경할 수 없으며, 잘못 입력한 경우 삭제 후 재등록한다.
func (s *TransactionService) UpdateTransaction(id uint, req CreateTransactionRequest) (*models.Transaction, error) {
	if req.Type != models.TransactionTypeBuy && req.Type != models.TransactionTypeSell {
		return nil, fmt.Errorf("invalid transaction type: %s", req.Type)
	}
	if req.Quantity <= 0 {
		return nil, errors.New("quantity must be greater than 0")
	}
	if req.Price <= 0 {
		return nil, errors.New("price must be greater than 0")
	}
	if req.Fee < 0 {
		return nil, errors.New("fee cannot be negative")
	}

	var existing models.Transaction
	if err := s.db.First(&existing, id).Error; err != nil {
		return nil, fmt.Errorf("transaction not found: %w", err)
	}
	upd := existing
	upd.Type = req.Type
	upd.Date = req.Date
	upd.Price = req.Price
	upd.Quantity = req.Quantity
	upd.Fee = req.Fee
	upd.Notes = req.Notes
	if err := s.db.Transaction(func(tx *gorm.DB) error { return s.rewriteFrom(tx, &existing, &upd) }); err != nil {
		return nil, err
	}
	return &upd, nil
}

// applyTxEffect 는 (qty, totalCost) 에 거래 1건의 효과를 적용하고,
// 매도면 실현손익 행을 생성한다. baseAvg 는 매도 시점 평단가(현재 평단가)이다.
func (s *TransactionService) applyTxEffect(tx *gorm.DB, txn *models.Transaction, qty, totalCost *float64, baseAvg float64, currency string) error {
	switch txn.Type {
	case models.TransactionTypeBuy:
		*qty += txn.Quantity
		*totalCost += txn.Price*txn.Quantity + txn.Fee
	case models.TransactionTypeSell:
		if txn.Quantity > *qty+1e-9 {
			return fmt.Errorf("매도 수량(%.4f)이 보유 수량(%.4f)을 초과합니다", txn.Quantity, *qty)
		}
		profit := (txn.Price-baseAvg)*txn.Quantity - txn.Fee
		costBasis := baseAvg * txn.Quantity
		profitPercent := 0.0
		if costBasis > 0 {
			profitPercent = (profit / costBasis) * 100
		}
		pnl := &models.RealizedPnL{
			TransactionID: txn.ID,
			AccountID:     txn.AccountID,
			AssetID:       txn.AssetID,
			Date:          txn.Date,
			Quantity:      txn.Quantity,
			BuyAvgPrice:   baseAvg,
			SellPrice:     txn.Price,
			Fee:           txn.Fee,
			Profit:        profit,
			ProfitPercent: profitPercent,
			Currency:      currency,
			Notes:         txn.Notes,
		}
		if err := tx.Create(pnl).Error; err != nil {
			return fmt.Errorf("failed to create realized pnl: %w", err)
		}
		*qty -= txn.Quantity
		*totalCost -= baseAvg * txn.Quantity
	default:
		return fmt.Errorf("invalid transaction type: %s", txn.Type)
	}
	if *qty < 0 {
		*qty = 0
	}
	if *totalCost < 0 {
		*totalCost = 0
	}
	return nil
}

// DeleteTransaction 은 거래를 삭제하고 그 날짜 이후의 보유/실현손익을 다시 계산한다.
func (s *TransactionService) DeleteTransaction(transactionID uint) error {
	var existing models.Transaction
	if err := s.db.First(&existing, transactionID).Error; err != nil {
		return fmt.Errorf("transaction not found: %w", err)
	}
	return s.db.Transaction(func(tx *gorm.DB) error { return s.rewriteFrom(tx, &existing, nil) })
}
