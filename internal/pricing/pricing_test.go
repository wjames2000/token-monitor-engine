package pricing

import (
	"math"
	"testing"
)

func floatEqual(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

func TestNewMatcher(t *testing.T) {
	m := NewMatcher()
	if m == nil {
		t.Fatal("NewMatcher() returned nil")
	}
	if len(m.builtin) != len(DefaultPrices) {
		t.Errorf("builtin has %d entries, want %d", len(m.builtin), len(DefaultPrices))
	}
}

func TestMatchPrice_Exact(t *testing.T) {
	m := NewMatcher()
	price, found := m.MatchPrice("gpt-4o")
	if !found {
		t.Fatal("gpt-4o should be found")
	}
	if !floatEqual(price.Input, 5.0, 1e-9) {
		t.Errorf("gpt-4o input = %f, want 5.0", price.Input)
	}
	if !floatEqual(price.Output, 15.0, 1e-9) {
		t.Errorf("gpt-4o output = %f, want 15.0", price.Output)
	}
	if !floatEqual(price.OutputCached, 7.5, 1e-9) {
		t.Errorf("gpt-4o output_cached = %f, want 7.5", price.OutputCached)
	}
}

func TestMatchPrice_Prefix(t *testing.T) {
	m := NewMatcher()
	price, found := m.MatchPrice("gpt-4o-2024-08-06")
	if !found {
		t.Fatal("gpt-4o-2024-08-06 should match gpt-4o by prefix")
	}
	if price.Input != 5.0 {
		t.Errorf("prefix matched price input = %f, want 5.0", price.Input)
	}
}

func TestMatchPrice_NotFound(t *testing.T) {
	m := NewMatcher()
	_, found := m.MatchPrice("nonexistent-model")
	if found {
		t.Error("nonexistent-model should not be found")
	}
}

func TestMatchPrice_RuntimeOverride(t *testing.T) {
	m := NewMatcher()
	m.MergeRuntime(map[string]PriceEntry{
		"gpt-4o": {Input: 1.0, Output: 2.0, OutputCached: 1.0},
	})
	price, found := m.MatchPrice("gpt-4o")
	if !found {
		t.Fatal("gpt-4o should be found")
	}
	if price.Input != 1.0 {
		t.Errorf("runtime override input = %f, want 1.0", price.Input)
	}
}

func TestMatchPrice_RuntimePrefixMatch(t *testing.T) {
	m := NewMatcher()
	m.MergeRuntime(map[string]PriceEntry{
		"custom-model": {Input: 10.0, Output: 20.0},
	})
	price, found := m.MatchPrice("custom-model-2024-08-06")
	if !found {
		t.Fatal("custom-model-2024-08-06 should match custom-model by prefix")
	}
	if price.Input != 10.0 {
		t.Errorf("runtime prefix match input = %f, want 10.0", price.Input)
	}
}

func TestIsPriced(t *testing.T) {
	m := NewMatcher()
	if !m.IsPriced("gpt-4o") {
		t.Error("gpt-4o should be priced")
	}
	if m.IsPriced("unknown") {
		t.Error("unknown should not be priced")
	}
}

func TestCalculateCost_KnownModel(t *testing.T) {
	m := NewMatcher()
	cost := m.CalculateCost("gpt-4o", 1200, 800, 200)
	// input: 1200/1000*5.0 = 6.0
	// uncached: (800-200)/1000*15.0 = 9.0
	// cached: 200/1000*7.5 = 1.5
	// total: 16.5
	expected := 16.5
	if !floatEqual(cost, expected, 1e-9) {
		t.Errorf("cost = %f, want %f", cost, expected)
	}
}

func TestCalculateCost_UnknownModel(t *testing.T) {
	m := NewMatcher()
	cost := m.CalculateCost("unknown-model", 100, 100, 0)
	if !floatEqual(cost, 0.0, 1e-9) {
		t.Errorf("unknown model cost = %f, want 0.0", cost)
	}
}

func TestCalculateCost_NoCachedPrice(t *testing.T) {
	m := NewMatcher()
	// deepseek-chat has no OutputCached (0.0)
	cost := m.CalculateCost("deepseek-chat", 3000, 1500, 500)
	// input: 3000/1000*0.14 = 0.42
	// uncached: (1500-500)/1000*0.28 = 0.28
	// cached: 500/1000*0.28 = 0.14 (falls back to output price)
	// total: 0.84
	expected := 0.84
	if !floatEqual(cost, expected, 1e-9) {
		t.Errorf("cost = %f, want %f", cost, expected)
	}
}

func TestCalculateCost_ZeroTokens(t *testing.T) {
	m := NewMatcher()
	cost := m.CalculateCost("gpt-4o", 0, 0, 0)
	if !floatEqual(cost, 0.0, 1e-9) {
		t.Errorf("zero token cost = %f, want 0.0", cost)
	}
}

func TestCalculateCost_CachedExceedsTotal(t *testing.T) {
	m := NewMatcher()
	cost := m.CalculateCost("gpt-4o", 100, 100, 200)
	// cached > total, should clamp uncached to 0
	expected := float64(100)/1000*5.0 + 0 + float64(200)/1000*7.5
	if !floatEqual(cost, expected, 1e-9) {
		t.Errorf("cost with cached>total = %f, want %f", cost, expected)
	}
}
