package budget

import (
	"time"

	"token-monitor-engine/internal/db"
)

type Status struct {
	DailyCost        float64 `json:"daily_cost"`
	DailyLimit       float64 `json:"daily_limit"`
	DailyWarning     bool    `json:"daily_warning"`
	DailyExceeded    bool    `json:"daily_exceeded"`
	MonthlyCost      float64 `json:"monthly_cost"`
	MonthlyLimit     float64 `json:"monthly_limit"`
	MonthlyWarning   bool    `json:"monthly_warning"`
	MonthlyExceeded  bool    `json:"monthly_exceeded"`
}

type Calculator struct {
	database     *db.Database
	dailyLimit   float64
	monthlyLimit float64
}

func NewCalculator(database *db.Database) *Calculator {
	return &Calculator{
		database:     database,
		dailyLimit:   1.00,
		monthlyLimit: 20.00,
	}
}

func (c *Calculator) WithLimits(daily, monthly float64) *Calculator {
	if daily > 0 {
		c.dailyLimit = daily
	}
	if monthly > 0 {
		c.monthlyLimit = monthly
	}
	return c
}

func (c *Calculator) GetStatus() (*Status, error) {
	today := time.Now().UTC().Format("2006-01-02")
	month := time.Now().UTC().Format("2006-01")

	dailyCost, err := c.database.SumCostByDate(today)
	if err != nil {
		return nil, err
	}
	monthlyCost, err := c.database.SumCostByMonth(month)
	if err != nil {
		return nil, err
	}

	status := &Status{
		DailyCost:      dailyCost,
		DailyLimit:     c.dailyLimit,
		MonthlyCost:    monthlyCost,
		MonthlyLimit:   c.monthlyLimit,
	}
	status.DailyWarning = dailyCost >= c.dailyLimit*0.8 && dailyCost < c.dailyLimit
	status.DailyExceeded = dailyCost >= c.dailyLimit
	status.MonthlyWarning = monthlyCost >= c.monthlyLimit*0.8 && monthlyCost < c.monthlyLimit
	status.MonthlyExceeded = monthlyCost >= c.monthlyLimit

	return status, nil
}
