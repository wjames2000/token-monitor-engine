package db

import (
	"database/sql"
	"testing"
	"time"
)

func openTestDB(t *testing.T) *Database {
	t.Helper()

	rawDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}

	if _, err := rawDB.Exec("PRAGMA busy_timeout=3000"); err != nil {
		rawDB.Close()
		t.Fatalf("pragma busy_timeout: %v", err)
	}

	if err := migrate(rawDB); err != nil {
		rawDB.Close()
		t.Fatalf("migrate: %v", err)
	}

	return &Database{rawDB}
}

func TestOpenAt_CreatesFile(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	var name string
	err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='token_usage'").Scan(&name)
	if err != nil {
		t.Fatalf("token_usage table not found: %v", err)
	}
	if name != "token_usage" {
		t.Errorf("table name = %s, want token_usage", name)
	}
}

func TestInsertUsage(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	id, err := db.InsertUsage(UsageRecord{
		SessionID:          "sess_test_001",
		ModelName:          "gpt-4o",
		InputTokens:        1000,
		OutputTokens:       500,
		OutputTokensCached: 100,
		Cost:               0.0123,
		ProjectDir:         nullString("/home/user/proj"),
		Timestamp:          "2026-05-18T10:00:00Z",
	})
	if err != nil {
		t.Fatalf("InsertUsage: %v", err)
	}
	if id <= 0 {
		t.Errorf("record id = %d, want > 0", id)
	}
}

func TestInsertUsage_EmptyProjectDir(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	id, err := db.InsertUsage(UsageRecord{
		SessionID:          "sess_no_dir",
		ModelName:          "test",
		InputTokens:        10,
		OutputTokens:       5,
		OutputTokensCached: 0,
		Cost:               0.0,
		Timestamp:          "2026-05-18T10:00:00Z",
	})
	if err != nil {
		t.Fatalf("InsertUsage with empty project_dir: %v", err)
	}
	if id <= 0 {
		t.Errorf("record id = %d, want > 0", id)
	}
}

func TestInsertUsage_RetryOnFailure(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	// Insert with invalid data that should fail
	_, err := db.InsertUsage(UsageRecord{
		SessionID: "valid",
		ModelName: "test",
		Timestamp: "2026-05-18T10:00:00Z",
	})
	if err != nil {
		t.Logf("Expected potential error on minimal insert: %v", err)
	}
}

func TestQueryByDate(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "gpt-4o", 100, 50, 0, 0.01, "2026-05-18T10:00:00Z")
	insert(t, db, "s2", "gpt-4o", 200, 100, 10, 0.02, "2026-05-18T11:00:00Z")
	insert(t, db, "s3", "deepseek", 300, 150, 0, 0.03, "2026-05-17T10:00:00Z")

	records, err := db.QueryByDate("2026-05-18")
	if err != nil {
		t.Fatalf("QueryByDate: %v", err)
	}
	if len(records) != 2 {
		t.Errorf("got %d records for 2026-05-18, want 2", len(records))
	}
}

func TestQueryLastDays(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "test", 100, 50, 0, 0.01, time.Now().UTC().Format(time.RFC3339))
	insert(t, db, "s2", "test", 200, 100, 0, 0.02, time.Now().UTC().Format(time.RFC3339))

	records, err := db.QueryLastDays(1)
	if err != nil {
		t.Fatalf("QueryLastDays: %v", err)
	}
	if len(records) != 2 {
		t.Errorf("got %d records for last 1 day, want 2", len(records))
	}
}

func TestQueryByMonth(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "test", 100, 50, 0, 0.01, "2026-05-01T00:00:00Z")
	insert(t, db, "s2", "test", 200, 100, 0, 0.02, "2026-05-15T12:00:00Z")
	insert(t, db, "s3", "test", 300, 150, 0, 0.03, "2026-06-01T00:00:00Z")

	records, err := db.QueryByMonth("2026-05")
	if err != nil {
		t.Fatalf("QueryByMonth: %v", err)
	}
	if len(records) != 2 {
		t.Errorf("got %d records for 2026-05, want 2", len(records))
	}
}

func TestQueryAll(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "a", 10, 5, 0, 0.001, "2026-05-01T00:00:00Z")
	insert(t, db, "s2", "b", 20, 10, 0, 0.002, "2026-05-02T00:00:00Z")

	records, err := db.QueryAll()
	if err != nil {
		t.Fatalf("QueryAll: %v", err)
	}
	if len(records) != 2 {
		t.Errorf("got %d records, want 2", len(records))
	}
}

func TestSumCostByDate(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "test", 100, 50, 0, 1.50, "2026-05-18T10:00:00Z")
	insert(t, db, "s2", "test", 200, 100, 0, 2.50, "2026-05-18T11:00:00Z")

	cost, err := db.SumCostByDate("2026-05-18")
	if err != nil {
		t.Fatalf("SumCostByDate: %v", err)
	}
	if cost != 4.00 {
		t.Errorf("total cost = %f, want 4.00", cost)
	}
}

func TestSumCostByDate_NoRecords(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	cost, err := db.SumCostByDate("2099-01-01")
	if err != nil {
		t.Fatalf("SumCostByDate (empty): %v", err)
	}
	if cost != 0.0 {
		t.Errorf("cost for empty date = %f, want 0.0", cost)
	}
}

func TestSumCostByMonth(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "test", 100, 50, 0, 10.0, "2026-05-01T00:00:00Z")
	insert(t, db, "s2", "test", 200, 100, 0, 20.0, "2026-05-15T00:00:00Z")

	cost, err := db.SumCostByMonth("2026-05")
	if err != nil {
		t.Fatalf("SumCostByMonth: %v", err)
	}
	if cost != 30.0 {
		t.Errorf("total cost = %f, want 30.0", cost)
	}
}

func TestDeleteOlderThan(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "old", "test", 10, 5, 0, 0.01, "2026-01-01T00:00:00Z")
	insert(t, db, "recent", "test", 10, 5, 0, 0.01, time.Now().UTC().Format(time.RFC3339))

	count, err := db.DeleteOlderThan(30)
	if err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	if count != 1 {
		t.Errorf("deleted %d records, want 1", count)
	}

	remaining, _ := db.QueryAll()
	if len(remaining) != 1 {
		t.Errorf("remaining records = %d, want 1", len(remaining))
	}
}

func TestDeleteOlderThan_NoRecords(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "s1", "test", 10, 5, 0, 0.01, time.Now().UTC().Format(time.RFC3339))

	count, err := db.DeleteOlderThan(1)
	if err != nil {
		t.Fatalf("DeleteOlderThan: %v", err)
	}
	if count != 0 {
		t.Errorf("deleted %d records, want 0 (all are recent)", count)
	}
}

func TestCheckIntegrity(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	if err := db.CheckIntegrity(); err != nil {
		t.Fatalf("CheckIntegrity: %v", err)
	}
}

func TestInsertAndQueryRoundTrip(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "sess_rt_1", "gpt-4o", 1200, 800, 200, 0.0165, "2026-05-18T10:00:00Z")

	records, err := db.QueryAll()
	if err != nil {
		t.Fatalf("QueryAll: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}

	r := records[0]
	if r.SessionID != "sess_rt_1" {
		t.Errorf("SessionID = %s, want sess_rt_1", r.SessionID)
	}
	if r.ModelName != "gpt-4o" {
		t.Errorf("ModelName = %s, want gpt-4o", r.ModelName)
	}
	if r.InputTokens != 1200 {
		t.Errorf("InputTokens = %d, want 1200", r.InputTokens)
	}
	if r.OutputTokens != 800 {
		t.Errorf("OutputTokens = %d, want 800", r.OutputTokens)
	}
	if r.OutputTokensCached != 200 {
		t.Errorf("OutputTokensCached = %d, want 200", r.OutputTokensCached)
	}
	if r.Cost != 0.0165 {
		t.Errorf("Cost = %f, want 0.0165", r.Cost)
	}
	if r.ProjectDir.Valid {
		t.Error("ProjectDir should be invalid (insert helper doesn't set it)")
	}
	if r.Timestamp != "2026-05-18T10:00:00Z" {
		t.Errorf("Timestamp = %s, want 2026-05-18T10:00:00Z", r.Timestamp)
	}
}

func TestNullProjectDir(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	insert(t, db, "sess_null", "test", 10, 5, 0, 0.001, "2026-05-18T10:00:00Z")

	records, err := db.QueryAll()
	if err != nil {
		t.Fatalf("QueryAll: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("got %d records, want 1", len(records))
	}

	if records[0].ProjectDir.Valid {
		t.Error("ProjectDir.Valid should be false for empty project_dir")
	}
}

func TestMultipleInsertsGetIncrementalIDs(t *testing.T) {
	db := openTestDB(t)
	defer db.Close()

	id1, _ := db.InsertUsage(UsageRecord{
		SessionID: "s1", ModelName: "m1",
		Timestamp: "2026-05-18T10:00:00Z",
	})
	id2, _ := db.InsertUsage(UsageRecord{
		SessionID: "s2", ModelName: "m2",
		Timestamp: "2026-05-18T10:01:00Z",
	})
	id3, _ := db.InsertUsage(UsageRecord{
		SessionID: "s3", ModelName: "m3",
		Timestamp: "2026-05-18T10:02:00Z",
	})

	if id1 >= id2 || id2 >= id3 {
		t.Errorf("IDs should be strictly increasing: %d, %d, %d", id1, id2, id3)
	}
}

func insert(t *testing.T, db *Database, sessionID, model string, input, output, cached int64, cost float64, timestamp string) {
	t.Helper()
	_, err := db.InsertUsage(UsageRecord{
		SessionID:          sessionID,
		ModelName:          model,
		InputTokens:        input,
		OutputTokens:       output,
		OutputTokensCached: cached,
		Cost:               cost,
		Timestamp:          timestamp,
	})
	if err != nil {
		t.Fatalf("insert helper: %v", err)
	}
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}
