package services

import (
	"errors"
	"testing"
	"time"
)

// 환율 조회가 실패해도 마지막으로 받은 환율을 그대로 쓴다 (1300 으로 덮지 않음). 받은 적이 없으면 오류.
func TestUSDKRWFailureKeepsLastRate(t *testing.T) {
	down := func() (float64, error) { return 0, errors.New("down") }
	s := NewExchangeRateService()
	s.fetch = func() (float64, error) { return 1385.5, nil }
	if r, err := s.GetUSDToKRW(); err != nil || r != 1385.5 {
		t.Fatalf("첫 조회 = %v %v", r, err)
	}
	s.fetch = down
	s.cacheTime = time.Now().Add(-2 * time.Hour) // 캐시가 지나 다시 받는다
	if r, err := s.GetUSDToKRW(); err != nil || r != 1385.5 {
		t.Fatalf("실패 뒤 = %v %v (마지막 환율이어야 함)", r, err)
	}
	fresh := NewExchangeRateService()
	fresh.fetch = down
	if r, err := fresh.GetUSDToKRW(); err == nil || r != 0 {
		t.Fatalf("받은 적 없으면 오류 = %v %v", r, err)
	}
}
