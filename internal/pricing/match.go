package pricing

import (
	"regexp"
)

var dateSuffixRE = regexp.MustCompile(`-\d{4}-\d{2}-\d{2}$`)

type Matcher struct {
	builtin map[string]PriceEntry
	runtime map[string]PriceEntry
}

func NewMatcher() *Matcher {
	builtin := make(map[string]PriceEntry, len(DefaultPrices))
	for k, v := range DefaultPrices {
		builtin[k] = v
	}
	return &Matcher{
		builtin: builtin,
		runtime: make(map[string]PriceEntry),
	}
}

func (m *Matcher) MergeRuntime(prices map[string]PriceEntry) {
	if prices == nil {
		return
	}
	for k, v := range prices {
		m.runtime[k] = v
	}
}

func (m *Matcher) MatchPrice(modelName string) (PriceEntry, bool) {
	if p, ok := m.runtime[modelName]; ok {
		return p, true
	}
	if p, ok := m.builtin[modelName]; ok {
		return p, true
	}
	stripped := dateSuffixRE.ReplaceAllString(modelName, "")
	if stripped != modelName {
		if p, ok := m.runtime[stripped]; ok {
			return p, true
		}
		if p, ok := m.builtin[stripped]; ok {
			return p, true
		}
	}
	return PriceEntry{}, false
}

func (m *Matcher) CalculateCost(modelName string, inputTokens, outputTokens, outputTokensCached int64) float64 {
	price, found := m.MatchPrice(modelName)
	if !found {
		return 0.0
	}

	inputCost := float64(inputTokens) / 1000.0 * price.Input

	uncachedTokens := outputTokens - outputTokensCached
	if uncachedTokens < 0 {
		uncachedTokens = 0
	}
	outputUncachedCost := float64(uncachedTokens) / 1000.0 * price.Output

	outputCachedPrice := price.Output
	if price.OutputCached > 0 {
		outputCachedPrice = price.OutputCached
	}
	outputCachedCost := float64(outputTokensCached) / 1000.0 * outputCachedPrice

	return inputCost + outputUncachedCost + outputCachedCost
}

func (m *Matcher) IsPriced(modelName string) bool {
	_, found := m.MatchPrice(modelName)
	return found
}
