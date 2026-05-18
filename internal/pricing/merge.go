package pricing

func (m *Matcher) MergeRemote(remote, userPrices map[string]PriceEntry) int {
	updatedCount := 0
	for model, price := range remote {
		if _, isUserOverride := userPrices[model]; isUserOverride {
			continue
		}
		if existing, exists := m.builtin[model]; !exists || existing != price {
			m.builtin[model] = price
			updatedCount++
		}
	}
	for model, price := range userPrices {
		m.builtin[model] = price
	}
	return updatedCount
}

func (m *Matcher) GetAllPrices() map[string]PriceEntry {
	result := make(map[string]PriceEntry, len(m.builtin)+len(m.runtime))
	for k, v := range m.builtin {
		result[k] = v
	}
	for k, v := range m.runtime {
		result[k] = v
	}
	return result
}
