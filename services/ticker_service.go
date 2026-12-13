package services

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

// yahooClient: 응답 없는 연결이 영원히 붙잡지 않게 — 같은 종목을 기다리는 호출(single-flight)까지 모두 멈춘다
var yahooClient = &http.Client{Timeout: 20 * time.Second}

type priceCacheEntry struct {
	Price     *CurrentPrice
	FetchedAt time.Time
}

type TickerService struct {
	cacheMu    sync.RWMutex
	priceCache map[string]priceCacheEntry
	cacheTTL   time.Duration

	histCache2   dailyHistoryStore   // see ticker_history_cache.go (zero value usable)
	divEvCache   dividendEventsStore // see ticker_dividends.go (zero value usable)
	monthlyCache monthlySeriesStore  // see ticker_monthly.go (zero value usable)

	local LocalPriceSource // 펀드처럼 거래소 시세가 없는 자산 (nil 이면 없음)

	priceFlight singleflight.Group // 같은 종목의 현재가를 이미 받고 있으면 그 결과를 함께 쓴다
}

// sharedPrice: 캐시에 없을 때 현재가를 받아 캐시에 넣는다 — 같은 종목은 한 번에 하나만 받는다
func (s *TickerService) sharedPrice(ticker string) (*CurrentPrice, error) {
	v, err, _ := s.priceFlight.Do(ticker, func() (any, error) {
		if c, ok := s.getCached(ticker); ok {
			return c, nil
		}
		p, err := s.fetchPrice(ticker)
		if err != nil {
			return nil, err
		}
		s.setCache(ticker, p)
		return p, nil
	})
	if err != nil {
		return nil, err
	}
	p, _ := v.(*CurrentPrice)
	return p, nil
}

// LocalPriceSource: 거래소 시세가 없는 자산(펀드 FUND:…)의 가격을 앱 데이터(기준가)로 답한다.
type LocalPriceSource interface {
	Current(ticker string) *CurrentPrice
	History(ticker string) *PriceHistory
}

// SetLocalPrices: 펀드 티커는 Yahoo 대신 이 값으로 답한다.
func (s *TickerService) SetLocalPrices(src LocalPriceSource) { s.local = src }

func (s *TickerService) localCurrent(ticker string) *CurrentPrice {
	if s.local == nil {
		return nil
	}
	return s.local.Current(ticker)
}

func (s *TickerService) localHistory(ticker string) (*PriceHistory, error) {
	if s.local != nil {
		if h := s.local.History(ticker); h != nil && len(h.Points) > 0 {
			return h, nil
		}
	}
	return nil, fmt.Errorf("%s: 펀드 기준가가 아직 없습니다", ticker)
}

func NewTickerService() *TickerService {
	return &TickerService{
		priceCache: make(map[string]priceCacheEntry),
		cacheTTL:   5 * time.Minute,
	}
}

func (s *TickerService) getCached(ticker string) (*CurrentPrice, bool) {
	s.cacheMu.RLock()
	defer s.cacheMu.RUnlock()
	entry, ok := s.priceCache[ticker]
	if !ok || time.Since(entry.FetchedAt) > s.cacheTTL {
		return nil, false
	}
	return entry.Price, true
}

func (s *TickerService) setCache(ticker string, price *CurrentPrice) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.priceCache[ticker] = priceCacheEntry{Price: price, FetchedAt: time.Now()}
}

type TickerInfo struct {
	Symbol      string  `json:"symbol"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Sector      string  `json:"sector"`
	Currency    string  `json:"currency"`
	Exchange    string  `json:"exchange"`
	LogoURL     string  `json:"logo_url,omitempty"`
	Price       float64 `json:"price"`
	MarketCap   float64 `json:"market_cap"`
	Description string  `json:"description"`
}

type CurrentPrice struct {
	Symbol        string  `json:"symbol"`
	Price         float64 `json:"price"`
	Currency      string  `json:"currency"`
	Change        float64 `json:"change"`
	ChangePercent float64 `json:"change_percent"`
	PreviousClose float64 `json:"previous_close"`
	MarketState   string  `json:"market_state"`
}

// Yahoo Finance API를 사용한 티커 정보 조회
func (s *TickerService) GetTickerInfo(ticker string) (*TickerInfo, error) {
	ticker = strings.TrimSpace(strings.ToUpper(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker symbol is required")
	}

	// Yahoo Finance Query API 사용
	baseURL := "https://query2.finance.yahoo.com/v1/finance/search"
	params := url.Values{}
	params.Add("q", ticker)
	params.Add("quotesCount", "1")
	params.Add("newsCount", "0")

	fullURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := yahooClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch ticker info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result struct {
		Quotes []struct {
			Symbol    string  `json:"symbol"`
			ShortName string  `json:"shortname"`
			LongName  string  `json:"longname"`
			QuoteType string  `json:"quoteType"`
			Sector    string  `json:"sector"`
			Industry  string  `json:"industry"`
			Exchange  string  `json:"exchange"`
			Currency  string  `json:"currency"`
			MarketCap float64 `json:"marketCap"`
		} `json:"quotes"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(result.Quotes) == 0 {
		return nil, fmt.Errorf("ticker not found: %s", ticker)
	}

	quote := result.Quotes[0]

	name := quote.LongName
	if name == "" {
		name = quote.ShortName
	}

	assetType := "Stock"
	if quote.QuoteType == "ETF" {
		assetType = "ETF"
	}

	sector := quote.Sector
	if sector == "" {
		sector = quote.Industry
	}

	return &TickerInfo{
		Symbol:    quote.Symbol,
		Name:      name,
		Type:      assetType,
		Sector:    sector,
		Currency:  quote.Currency,
		Exchange:  quote.Exchange,
		LogoURL:   ResolveAssetLogoURL(quote.Symbol),
		MarketCap: quote.MarketCap,
	}, nil
}

// 간단한 티커 검색 (자동완성용)
// GetCurrentPrice returns the current price for a ticker
// GetCurrentPrices fetches prices for multiple tickers concurrently with caching
func (s *TickerService) GetCurrentPrices(tickers []string) map[string]*CurrentPrice {
	result := make(map[string]*CurrentPrice, len(tickers))
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Semaphore to limit concurrent requests
	sem := make(chan struct{}, 5)

	for _, t := range tickers {
		ticker := strings.TrimSpace(strings.ToUpper(t))
		if ticker == "" {
			continue
		}
		if IsFundTicker(ticker) { // 펀드: 앱에 저장된 기준가
			if p := s.localCurrent(ticker); p != nil {
				mu.Lock()
				result[ticker] = p
				mu.Unlock()
			}
			continue
		}

		// Check cache first
		if cached, ok := s.getCached(ticker); ok {
			mu.Lock()
			result[ticker] = cached
			mu.Unlock()
			continue
		}

		wg.Add(1)
		go func(tk string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			price, err := s.sharedPrice(tk)
			if err != nil || price == nil {
				return
			}
			mu.Lock()
			result[tk] = price
			mu.Unlock()
		}(ticker)
	}

	wg.Wait()
	return result
}

func (s *TickerService) GetCurrentPrice(ticker string) (*CurrentPrice, error) {
	ticker = strings.TrimSpace(strings.ToUpper(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker symbol is required")
	}
	if IsFundTicker(ticker) {
		if p := s.localCurrent(ticker); p != nil {
			return p, nil
		}
		return nil, fmt.Errorf("%s: 펀드 기준가가 아직 없습니다", ticker)
	}

	// Check cache
	if cached, ok := s.getCached(ticker); ok {
		return cached, nil
	}

	price, err := s.fetchPrice(ticker)
	if err != nil {
		return nil, err
	}
	s.setCache(ticker, price)
	return price, nil
}

func (s *TickerService) fetchPrice(ticker string) (*CurrentPrice, error) {
	// Yahoo Finance Quote API
	baseURL := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s", url.QueryEscape(ticker))

	req, err := http.NewRequest("GET", baseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := yahooClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch price: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Symbol             string  `json:"symbol"`
					Currency           string  `json:"currency"`
					RegularMarketPrice float64 `json:"regularMarketPrice"`
					PreviousClose      float64 `json:"previousClose"`
					MarketState        string  `json:"marketState"`
				} `json:"meta"`
			} `json:"result"`
		} `json:"chart"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(result.Chart.Result) == 0 {
		return nil, fmt.Errorf("no price data found for ticker: %s", ticker)
	}

	meta := result.Chart.Result[0].Meta
	change := meta.RegularMarketPrice - meta.PreviousClose
	changePercent := 0.0
	if meta.PreviousClose > 0 {
		changePercent = (change / meta.PreviousClose) * 100
	}

	return &CurrentPrice{
		Symbol:        meta.Symbol,
		Price:         meta.RegularMarketPrice,
		Currency:      meta.Currency,
		Change:        change,
		ChangePercent: changePercent,
		PreviousClose: meta.PreviousClose,
		MarketState:   meta.MarketState,
	}, nil
}

type PricePoint struct {
	Time   int64   `json:"time"` // unix seconds
	Close  float64 `json:"close"`
	High   float64 `json:"high,omitempty"`   // 0 = 없음 (RSI/MFI 계산용 고가)
	Low    float64 `json:"low,omitempty"`    // 0 = 없음
	Volume float64 `json:"volume,omitempty"` // 0 = 없음
}

type PriceHistory struct {
	Symbol    string       `json:"symbol"`
	Currency  string       `json:"currency"`
	Range     string       `json:"range"`
	Interval  string       `json:"interval"`
	GmtOffset int64        `json:"gmtoffset"`
	Points    []PricePoint `json:"points"`
}

// GetPriceHistory fetches historical close prices from Yahoo Finance chart API.
// rangeStr 예: 1mo, 3mo, 6mo, 1y, 5y / interval 예: 1d, 1wk, 1mo
func (s *TickerService) GetPriceHistory(ticker, rangeStr, interval string) (*PriceHistory, error) {
	ticker = strings.TrimSpace(strings.ToUpper(ticker))
	if ticker == "" {
		return nil, fmt.Errorf("ticker symbol is required")
	}
	if IsFundTicker(ticker) {
		return s.localHistory(ticker)
	}
	if rangeStr == "" {
		rangeStr = "6mo"
	}
	if interval == "" {
		interval = "1d"
	}
	// 국내 종목 일봉은 Yahoo 이력이 너무 짧으면 네이버 일봉으로 보완 (ticker_naver_daily.go)
	h, err := yahooPriceHistory(ticker, rangeStr, interval)
	return withKRDailyFallback(ticker, rangeStr, interval, h, err)
}

// yahooPriceHistory: Yahoo chart API 로 받은 이력 (보완 없이)
func yahooPriceHistory(ticker, rangeStr, interval string) (*PriceHistory, error) {
	baseURL := fmt.Sprintf("https://query1.finance.yahoo.com/v8/finance/chart/%s", url.QueryEscape(ticker))
	params := url.Values{}
	params.Add("range", rangeStr)
	params.Add("interval", interval)
	fullURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := yahooClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch price history: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	return parsePriceHistory(body, ticker, rangeStr, interval)
}

// parsePriceHistory 는 Yahoo chart 응답에서 종가/고가/저가/거래량을 뽑는다.
// 종가가 null(0)인 봉은 건너뛰고, 고가/저가/거래량이 null 이면 0(없음)으로 둔다.
func parsePriceHistory(body []byte, ticker, rangeStr, interval string) (*PriceHistory, error) {
	var result struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Symbol    string `json:"symbol"`
					Currency  string `json:"currency"`
					GmtOffset int64  `json:"gmtoffset"`
				} `json:"meta"`
				Timestamp  []int64 `json:"timestamp"`
				Indicators struct {
					Quote []struct {
						Close  []float64 `json:"close"`
						High   []float64 `json:"high"`
						Low    []float64 `json:"low"`
						Volume []float64 `json:"volume"`
					} `json:"quote"`
				} `json:"indicators"`
			} `json:"result"`
		} `json:"chart"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(result.Chart.Result) == 0 {
		return nil, fmt.Errorf("no history data found for ticker: %s", ticker)
	}

	r := result.Chart.Result[0]
	points := make([]PricePoint, 0, len(r.Timestamp))
	if len(r.Indicators.Quote) > 0 {
		q := r.Indicators.Quote[0]
		at := func(a []float64, i int) float64 {
			if i < len(a) && a[i] > 0 {
				return a[i]
			}
			return 0
		}
		for i, ts := range r.Timestamp {
			if c := at(q.Close, i); c > 0 {
				points = append(points, PricePoint{Time: ts, Close: c, High: at(q.High, i), Low: at(q.Low, i), Volume: at(q.Volume, i)})
			}
		}
	}

	return &PriceHistory{
		Symbol:    r.Meta.Symbol,
		Currency:  r.Meta.Currency,
		Range:     rangeStr,
		Interval:  interval,
		GmtOffset: r.Meta.GmtOffset,
		Points:    points,
	}, nil
}

func (s *TickerService) SearchTicker(query string) ([]TickerInfo, error) {
	query = strings.TrimSpace(strings.ToUpper(query))
	if query == "" || len(query) < 1 {
		return []TickerInfo{}, nil
	}
	// 한글 이름은 Yahoo 가 받지 못한다 (400) → 네이버 자동완성 (ticker_search_naver.go)
	if containsHangul(query) {
		return searchTickerNaver(query)
	}

	baseURL := "https://query2.finance.yahoo.com/v1/finance/search"
	params := url.Values{}
	params.Add("q", query)
	params.Add("quotesCount", "10")
	params.Add("newsCount", "0")

	fullURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req, err := http.NewRequest("GET", fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := yahooClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to search ticker: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status code: %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var result struct {
		Quotes []struct {
			Symbol    string `json:"symbol"`
			ShortName string `json:"shortname"`
			LongName  string `json:"longname"`
			QuoteType string `json:"quoteType"`
			Sector    string `json:"sector"`
			Industry  string `json:"industry"`
			Exchange  string `json:"exchange"`
		} `json:"quotes"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	tickers := make([]TickerInfo, 0, len(result.Quotes))
	for _, quote := range result.Quotes {
		name := quote.LongName
		if name == "" {
			name = quote.ShortName
		}

		assetType := "Stock"
		if quote.QuoteType == "ETF" {
			assetType = "ETF"
		}

		sector := quote.Sector
		if sector == "" {
			sector = quote.Industry
		}

		tickers = append(tickers, TickerInfo{
			Symbol:   quote.Symbol,
			Name:     name,
			Type:     assetType,
			Sector:   sector,
			Exchange: quote.Exchange,
		})
	}

	return tickers, nil
}
