package httpapi

import (
	"net/http"

	"stock-manager/models"
	"stock-manager/services"

	"github.com/gin-gonic/gin"
)

func registerAccountRoutes(api *gin.RouterGroup, s *Services) {
	accounts := api.Group("/accounts")
	{
		accounts.GET("", func(c *gin.Context) {
			res, err := s.Account.GetAllAccounts()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.GET("/:id", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			res, err := s.Account.GetAccount(id)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.POST("", func(c *gin.Context) {
			var req struct {
				Name          string  `json:"name"`
				Broker        string  `json:"broker"`
				AccountNumber string  `json:"account_number"`
				MarketType    string  `json:"market_type"`
				Currency      string  `json:"currency"`
				Description   string  `json:"description"`
				AccountType   string  `json:"account_type"`
				ForeignSettle string  `json:"foreign_settle"`
				FxFeePct      float64 `json:"fx_fee_pct"`
				NoCash        bool    `json:"no_cash"`
				FxSpreadPct   float64 `json:"fx_spread_pct"`
				FxDayDiscPct  float64 `json:"fx_day_disc_pct"`
				FxOffDiscPct  float64 `json:"fx_off_disc_pct"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			res, err := s.Account.CreateAccount(services.CreateAccountRequest{
				Name:          req.Name,
				Broker:        req.Broker,
				AccountNumber: req.AccountNumber,
				MarketType:    models.MarketType(req.MarketType),
				Currency:      req.Currency,
				Description:   req.Description,
				AccountType:   models.AccountType(req.AccountType),
				ForeignSettle: req.ForeignSettle,
				FxFeePct:      req.FxFeePct,
				NoCash:        req.NoCash,
				FxSpreadPct:   req.FxSpreadPct,
				FxDayDiscPct:  req.FxDayDiscPct,
				FxOffDiscPct:  req.FxOffDiscPct,
			})
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.PUT("/:id", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			var req struct {
				Name          string   `json:"name"`
				Broker        string   `json:"broker"`
				AccountNumber string   `json:"account_number"`
				MarketType    string   `json:"market_type"`
				Currency      string   `json:"currency"`
				Description   string   `json:"description"`
				AccountType   string   `json:"account_type"`
				ForeignSettle string   `json:"foreign_settle"`
				FxFeePct      *float64 `json:"fx_fee_pct"` // 없으면 그대로
				NoCash        *bool    `json:"no_cash"`    // 없으면 그대로
				FxSpreadPct   *float64 `json:"fx_spread_pct"`
				FxDayDiscPct  *float64 `json:"fx_day_disc_pct"`
				FxOffDiscPct  *float64 `json:"fx_off_disc_pct"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			res, err := s.Account.UpdateAccount(id, services.UpdateAccountRequest{
				Name:          req.Name,
				Broker:        req.Broker,
				AccountNumber: req.AccountNumber,
				MarketType:    models.MarketType(req.MarketType),
				Currency:      req.Currency,
				Description:   req.Description,
				AccountType:   models.AccountType(req.AccountType),
				ForeignSettle: req.ForeignSettle,
				FxFeePct:      req.FxFeePct,
				NoCash:        req.NoCash,
				FxSpreadPct:   req.FxSpreadPct,
				FxDayDiscPct:  req.FxDayDiscPct,
				FxOffDiscPct:  req.FxOffDiscPct,
			})
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.DELETE("/:id", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			if err := s.Account.DeleteAccount(id); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, gin.H{"status": "success"})
		})

		accounts.GET("/:id/dividends", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			res, err := s.Dividend.GetDividendsByAccount(id)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.GET("/:id/holdings", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			res, err := s.Holding.GetHoldingsByAccount(id)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})

		accounts.GET("/:id/transactions", func(c *gin.Context) {
			id, ok := parseProfileID(c, "id")
			if !ok {
				return
			}
			res, err := s.Transaction.GetTransactionsByAccount(id)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			c.JSON(http.StatusOK, res)
		})
	}
}
