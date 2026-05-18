package pricing

type PriceEntry struct {
	Input        float64 `json:"input"`
	Output       float64 `json:"output"`
	OutputCached float64 `json:"output_cached,omitempty"`
}

var DefaultPrices = map[string]PriceEntry{
	"gpt-4o":            {Input: 5.0, Output: 15.0, OutputCached: 7.5},
	"gpt-4o-mini":       {Input: 0.15, Output: 0.6, OutputCached: 0.3},
	"claude-3.5-sonnet": {Input: 3.0, Output: 15.0},
	"deepseek-chat":     {Input: 0.14, Output: 0.28},
}

type UserPriceFile struct {
	Version   int                    `json:"version"`
	UpdatedAt string                 `json:"updated_at,omitempty"`
	Prices    map[string]PriceEntry  `json:"prices"`
}
