package pricing

import (
	"testing"
)

func TestMergeRemote_NewEntries(t *testing.T) {
	m := NewMatcher()
	remote := map[string]PriceEntry{
		"new-model-a": {Input: 1.0, Output: 2.0},
		"new-model-b": {Input: 3.0, Output: 4.0},
	}
	count := m.MergeRemote(remote, nil)
	if count != 2 {
		t.Errorf("updated count = %d, want 2", count)
	}
	if !m.IsPriced("new-model-a") {
		t.Error("new-model-a should now be priced")
	}
}

func TestMergeRemote_OverwriteBuiltin(t *testing.T) {
	m := NewMatcher()
	originalBuiltin := len(m.builtin)
	remote := map[string]PriceEntry{
		"gpt-4o": {Input: 99.0, Output: 99.0},
	}
	count := m.MergeRemote(remote, nil)
	if count != 1 {
		t.Errorf("updated count = %d, want 1", count)
	}
	price, _ := m.MatchPrice("gpt-4o")
	if price.Input != 99.0 {
		t.Errorf("gpt-4o input after merge = %f, want 99.0", price.Input)
	}
	if len(m.builtin) != originalBuiltin {
		t.Errorf("builtin map grew from %d to %d", originalBuiltin, len(m.builtin))
	}
}

func TestMergeRemote_UserOverridePreserved(t *testing.T) {
	m := NewMatcher()
	userPrices := map[string]PriceEntry{
		"gpt-4o": {Input: 0.5, Output: 1.0},
	}
	remote := map[string]PriceEntry{
		"gpt-4o": {Input: 99.0, Output: 99.0},
	}
	count := m.MergeRemote(remote, userPrices)
	if count != 0 {
		t.Errorf("updated count = %d, want 0 (user override preserved)", count)
	}
	price, _ := m.MatchPrice("gpt-4o")
	if price.Input != 0.5 {
		t.Errorf("gpt-4o input after merge with override = %f, want 0.5", price.Input)
	}
}

func TestMergeRemote_NoDuplicates(t *testing.T) {
	m := NewMatcher()
	remote := map[string]PriceEntry{
		"gpt-4o": {Input: 5.0, Output: 15.0, OutputCached: 7.5},
	}
	count := m.MergeRemote(remote, nil)
	if count != 0 {
		t.Errorf("updated count for identical price = %d, want 0", count)
	}
}

func TestGetAllPrices(t *testing.T) {
	m := NewMatcher()
	m.MergeRuntime(map[string]PriceEntry{
		"runtime-model": {Input: 1.0, Output: 2.0},
	})
	all := m.GetAllPrices()
	if _, ok := all["runtime-model"]; !ok {
		t.Error("GetAllPrices should include runtime models")
	}
	if _, ok := all["gpt-4o"]; !ok {
		t.Error("GetAllPrices should include builtin models")
	}
}
