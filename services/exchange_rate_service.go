package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

type ExchangeRateService struct {
	cache      map[string]float64
	cacheTime  time.Time
	cacheMutex sync.RWMutex
	fetch      func() (float64, error) // nil 이면 exchangerate-api.com (테스트에서 바꾼다)
}

func NewExchangeRateService() *ExchangeRateService {
	return &ExchangeRateService{
		cache: make(map[string]float64),
	}
}

type ExchangeRateResponse struct {
	Rates map[string]float64 `json:"rates"`
	Base  string             `json:"base"`
	Date  string             `json:"date"`
}

// GetUSDToKRW returns the current USD to KRW exchange rate
func (s *ExchangeRateService) GetUSDToKRW() (float64, error) {
	s.cacheMutex.RLock()
	if time.Since(s.cacheTime) < 1*time.Hour && s.cache["USDKRW"] > 0 {
		rate := s.cache["USDKRW"]
		s.cacheMutex.RUnlock()
		return rate, nil
	}
	s.cacheMutex.RUnlock()

	fetch := s.fetch
	if fetch == nil {
		fetch = s.fetchDefault
	}
	rate, err := fetch()
	s.cacheMutex.Lock()
	defer s.cacheMutex.Unlock()
	if err == nil {
		s.cache["USDKRW"] = rate
		s.cacheTime = time.Now()
		return rate, nil
	}
	// 실패하면 마지막으로 받은 환율을 (오래됐어도) 그대로 쓰고 한 시간 뒤 다시 받는다 — 없으면 오류
	if last := s.cache["USDKRW"]; last > 0 {
		s.cacheTime = time.Now()
		return last, nil
	}
	return 0, fmt.Errorf("USD/KRW 환율 조회 실패: %w", err)
}

// fetchDefault: exchangerate-api 가 안 되면 야후 환율(USDKRW=X)로 — 서버를 막 켰을 때 한쪽이 막혀도 화면이 환율 오류로 멈추지 않게
func (s *ExchangeRateService) fetchDefault() (float64, error) {
	rate, err := s.fetchFromExchangeRateAPI()
	if err == nil {
		return rate, nil
	}
	if r := NewTickerService().FxRateNow("USD"); r > 1 {
		return r, nil
	}
	return 0, err
}

func (s *ExchangeRateService) fetchFromExchangeRateAPI() (float64, error) {
	url := "https://api.exchangerate-api.com/v4/latest/USD"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to create request: %w", err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("failed to fetch exchange rate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("failed to read response: %w", err)
	}

	var result ExchangeRateResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return 0, fmt.Errorf("failed to parse response: %w", err)
	}

	rate, ok := result.Rates["KRW"]
	if !ok {
		return 0, fmt.Errorf("KRW rate not found in response")
	}

	return rate, nil
}

// ConvertToKRW converts an amount from the given currency to KRW
func (s *ExchangeRateService) ConvertToKRW(amount float64, currency string) (float64, error) {
	if currency == "KRW" {
		return amount, nil
	}

	if currency == "USD" {
		rate, err := s.GetUSDToKRW()
		if err != nil {
			return 0, err
		}
		return amount * rate, nil
	}

	return 0, fmt.Errorf("unsupported currency: %s", currency)
}
