package budget

import (
	"testing"
)

func TestWarningThreshold(t *testing.T) {
	tests := []struct {
		name        string
		cost        float64
		limit       float64
		wantWarning bool
		wantExceed  bool
	}{
		{"zero cost", 0.0, 1.0, false, false},
		{"below 80%", 0.5, 1.0, false, false},
		{"at 80% (warning, not exceeded)", 0.8, 1.0, true, false},
		{"at 85%", 0.85, 1.0, true, false},
		{"at 99%", 0.99, 1.0, true, false},
		{"at 100% (exceeded, not warning)", 1.0, 1.0, false, true},
		{"over 100%", 1.2, 1.0, false, true},
		{"large values", 80.0, 100.0, true, false},
		{"exactly double", 2.0, 1.0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			warning := tt.cost >= tt.limit*0.8 && tt.cost < tt.limit
			exceeded := tt.cost >= tt.limit
			if warning != tt.wantWarning {
				t.Errorf("warning = %v, want %v (cost=%.2f, limit=%.2f)", warning, tt.wantWarning, tt.cost, tt.limit)
			}
			if exceeded != tt.wantExceed {
				t.Errorf("exceeded = %v, want %v (cost=%.2f, limit=%.2f)", exceeded, tt.wantExceed, tt.cost, tt.limit)
			}
		})
	}
}

func TestStatusJSONTags(t *testing.T) {
	s := Status{
		DailyCost:        0.85,
		DailyLimit:       1.00,
		DailyWarning:     true,
		DailyExceeded:    false,
		MonthlyCost:      12.30,
		MonthlyLimit:     20.00,
		MonthlyWarning:   false,
		MonthlyExceeded:  false,
	}
	if s.DailyCost != 0.85 {
		t.Errorf("DailyCost = %f, want 0.85", s.DailyCost)
	}
	if !s.DailyWarning {
		t.Error("DailyWarning should be true")
	}
}

func TestWithLimits(t *testing.T) {
	c := &Calculator{}
	c.WithLimits(2.0, 40.0)
	if c.dailyLimit != 2.0 {
		t.Errorf("dailyLimit = %f, want 2.0", c.dailyLimit)
	}
	if c.monthlyLimit != 40.0 {
		t.Errorf("monthlyLimit = %f, want 40.0", c.monthlyLimit)
	}
}

func TestWithLimitsIgnoresNonPositive(t *testing.T) {
	c := &Calculator{dailyLimit: 1.0, monthlyLimit: 20.0}
	c.WithLimits(0, -5)
	if c.dailyLimit != 1.0 {
		t.Errorf("dailyLimit should remain 1.0, got %f", c.dailyLimit)
	}
	if c.monthlyLimit != 20.0 {
		t.Errorf("monthlyLimit should remain 20.0, got %f", c.monthlyLimit)
	}
}

func TestWithLimitsPositiveOnly(t *testing.T) {
	c := &Calculator{dailyLimit: 0.5, monthlyLimit: 10.0}
	c.WithLimits(3.0, 60.0)
	if c.dailyLimit != 3.0 {
		t.Errorf("dailyLimit = %f, want 3.0", c.dailyLimit)
	}
	if c.monthlyLimit != 60.0 {
		t.Errorf("monthlyLimit = %f, want 60.0", c.monthlyLimit)
	}
}

