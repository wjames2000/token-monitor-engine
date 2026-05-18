package export

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"token-monitor-engine/internal/db"
)

func makeRecord(sessionID, modelName string, input, output, cached int64, cost float64, projDir, ts string) db.UsageRecord {
	return db.UsageRecord{
		SessionID:          sessionID,
		ModelName:          modelName,
		InputTokens:        input,
		OutputTokens:       output,
		OutputTokensCached: cached,
		Cost:               cost,
		ProjectDir:         sql.NullString{String: projDir, Valid: projDir != ""},
		Timestamp:          ts,
	}
}

func TestToCSV_Basic(t *testing.T) {
	dir := t.TempDir()
	filepath := filepath.Join(dir, "test.csv")

	records := []db.UsageRecord{
		makeRecord("sess_001", "gpt-4o", 1200, 800, 200, 0.0165, "/home/user/proj", "2026-05-17T08:30:00Z"),
		makeRecord("sess_002", "deepseek-chat", 3000, 1500, 0, 0.00126, "", "2026-05-17T09:00:00Z"),
	}

	count, err := ToCSV(records, filepath)
	if err != nil {
		t.Fatalf("ToCSV: %v", err)
	}
	if count != 2 {
		t.Errorf("exported count = %d, want 2", count)
	}

	data, err := os.ReadFile(filepath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "session_id") {
		t.Error("CSV missing header row")
	}
	if !strings.Contains(content, "sess_001") {
		t.Error("CSV missing sess_001 data")
	}
	if !strings.Contains(content, "0.016500") {
		t.Error("CSV cost format wrong, want 0.016500")
	}
	if !strings.Contains(content, "200") {
		t.Error("CSV missing output_tokens_cached=200")
	}
}

func TestToCSV_Empty(t *testing.T) {
	dir := t.TempDir()
	filepath := filepath.Join(dir, "empty.csv")

	count, err := ToCSV([]db.UsageRecord{}, filepath)
	if err != nil {
		t.Fatalf("ToCSV empty: %v", err)
	}
	if count != 0 {
		t.Errorf("count = %d, want 0", count)
	}
}

func TestToCSV_CommaInProjectDir(t *testing.T) {
	dir := t.TempDir()
	filepath := filepath.Join(dir, "comma.csv")

	records := []db.UsageRecord{
		makeRecord("sess_003", "gpt-4o", 100, 50, 0, 0.001, "/path/with,comma", "2026-05-17T10:00:00Z"),
	}

	_, err := ToCSV(records, filepath)
	if err != nil {
		t.Fatalf("ToCSV: %v", err)
	}

	data, err := os.ReadFile(filepath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, `"`) {
		t.Error("CSV should quote project_dir containing comma")
	}
}

func TestToCSV_BOM(t *testing.T) {
	dir := t.TempDir()
	filepath := filepath.Join(dir, "bom.csv")

	records := []db.UsageRecord{
		makeRecord("sess_001", "model", 100, 50, 0, 0.0, "", "2026-05-17T00:00:00Z"),
	}

	_, err := ToCSV(records, filepath)
	if err != nil {
		t.Fatalf("ToCSV: %v", err)
	}

	data, err := os.ReadFile(filepath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	if len(data) < 3 || data[0] != 0xEF || data[1] != 0xBB || data[2] != 0xBF {
		t.Error("CSV file missing UTF-8 BOM header")
	}
}
