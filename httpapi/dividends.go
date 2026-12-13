package httpapi

import (
	"net/http"
	"strconv"

	"stock-manager/services"

	"github.com/gin-gonic/gin"
)

func registerDividendRoutes(api *gin.RouterGroup, s *Services) {
	dividends := api.Group("/dividends")
	{
		dividends.POST("", func(c *gin.Context) {
			var req struct {
				AccountID  uint    `json:"account_id"`
				AssetID    uint    `json:"asset_id"`
				Date       string  `json:"date"`
				Amount     float64 `json:"amount"`
				Tax        float64 `json:"tax"`
				Currency   string  `json:"currency"`
				IsReceived bool    `json:"is_received"`
				Notes      string  `json:"notes"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			parsedDate, err := ParseDate(req.Date)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date format"})
				return
			}
			res, err := s.Dividend.CreateDividend(services.CreateDividendRequest{
				AccountID:  req.AccountID,
				AssetID:    req.AssetID,
				Date:       parsedDate,
				Amount:     req.Amount,
				Tax:        req.Tax,
				Currency:   req.Currency,
				IsReceived: req.IsReceived,
				Notes:      req.Notes,
			})
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			if s.DividendScore != nil {
				if hc, err := s.DividendScore.CheckDividend(res.ID); err == nil {
					res.HoldingCheck = hc // 이 배당으로 본 보유 수량이 앱과 다를 때
				}
			}
			c.JSON(http.StatusOK, res)
		})

		dividends.PUT("/:id", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			var req struct {
				AccountID  uint    `json:"account_id"`
				AssetID    uint    `json:"asset_id"`
				Date       string  `json:"date"`
				Amount     float64 `json:"amount"`
				Tax        float64 `json:"tax"`
				Currency   string  `json:"currency"`
				IsReceived bool    `json:"is_received"`
				Notes      string  `json:"notes"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			parsedDate, err := ParseDate(req.Date)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid date format"})
				return
			}
			res, err := s.Dividend.UpdateDividend(id, services.CreateDividendRequest{
				AccountID:  req.AccountID,
				AssetID:    req.AssetID,
				Date:       parsedDate,
				Amount:     req.Amount,
				Tax:        req.Tax,
				Currency:   req.Currency,
				IsReceived: req.IsReceived,
				Notes:      req.Notes,
			})
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			if s.DividendScore != nil {
				if hc, err := s.DividendScore.CheckDividend(res.ID); err == nil {
					res.HoldingCheck = hc // 이 배당으로 본 보유 수량이 앱과 다를 때
				}
			}
			c.JSON(http.StatusOK, res)
		})

		dividends.DELETE("/:id", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			if err := s.Dividend.DeleteDividend(id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "success"})
		})

		dividends.GET("/monthly", func(c *gin.Context) {
			startDate := c.Query("startDate")
			endDate := c.Query("endDate")
			start, err := ParseDate(startDate)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid startDate"})
				return
			}
			end, err := ParseDate(endDate)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid endDate"})
				return
			}
			res, err := s.Dividend.GetMonthlyDividends(start, end)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		dividends.GET("/monthly/account/:accountId", func(c *gin.Context) {
			accountId, ok := parseProfileID(c, "accountId")
			if !ok {
				return
			}
			startDate := c.Query("startDate")
			endDate := c.Query("endDate")
			start, err := ParseDate(startDate)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid startDate"})
				return
			}
			end, err := ParseDate(endDate)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "invalid endDate"})
				return
			}
			res, err := s.Dividend.GetMonthlyDividendsByAccount(accountId, start, end)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		dividends.GET("/stats", func(c *gin.Context) {
			res, err := s.Dividend.GetDividendStats()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		// 예정 배당 (대시보드용, HTTP 전용): 입금 전 회차 · 미리 넣은 기록 · 배당락 추정. days 기본 45, 최대 120
		dividends.GET("/upcoming", func(c *gin.Context) {
			days := services.UpcomingDaysDefault
			if v := c.Query("days"); v != "" {
				n, err := strconv.Atoi(v)
				if err != nil || n <= 0 {
					c.JSON(http.StatusBadRequest, gin.H{"error": "days 는 1 이상의 정수여야 합니다"})
					return
				}
				days = n
			}
			res, err := s.DividendScore.GetUpcoming(days, nil)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		dividends.GET("/all", func(c *gin.Context) {
			res, err := s.Dividend.GetAllDividends()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})
	}
}
