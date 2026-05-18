package export

import (
	"encoding/csv"
	"fmt"
	"os"
	"strings"

	"token-monitor-engine/internal/db"
)

func ToCSV(records []db.UsageRecord, filepath string) (int, error) {
	f, err := os.Create(filepath)
	if err != nil {
		return 0, fmt.Errorf("create file: %w", err)
	}
	defer f.Close()

	if _, err := f.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return 0, fmt.Errorf("write BOM: %w", err)
	}

	writer := csv.NewWriter(f)
	defer writer.Flush()

	header := []string{
		"session_id", "model_name", "input_tokens",
		"output_tokens", "output_tokens_cached",
		"cost", "project_dir", "timestamp",
	}
	if err := writer.Write(header); err != nil {
		return 0, err
	}

	for _, r := range records {
		projDir := r.ProjectDir.String
		if strings.ContainsAny(projDir, ",\"\n") {
			projDir = fmt.Sprintf(`"%s"`, strings.ReplaceAll(projDir, `"`, `""`))
		}
		row := []string{
			r.SessionID,
			r.ModelName,
			fmt.Sprintf("%d", r.InputTokens),
			fmt.Sprintf("%d", r.OutputTokens),
			fmt.Sprintf("%d", r.OutputTokensCached),
			fmt.Sprintf("%.6f", r.Cost),
			projDir,
			r.Timestamp,
		}
		if err := writer.Write(row); err != nil {
			return 0, err
		}
	}

	return len(records), nil
}
