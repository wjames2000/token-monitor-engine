package db

import (
	"database/sql"
	"fmt"
)

type UsageRecord struct {
	ID                 int64
	SessionID          string
	ModelName          string
	InputTokens        int64
	OutputTokens       int64
	OutputTokensCached int64
	Cost               float64
	ProjectDir         sql.NullString
	Timestamp          string
	CreatedAt          string
}

func (d *Database) InsertUsage(r UsageRecord) (int64, error) {
	execInsert := func() (int64, error) {
		result, err := d.DB.Exec(`
			INSERT INTO token_usage
				(session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			r.SessionID, r.ModelName, r.InputTokens, r.OutputTokens, r.OutputTokensCached,
			r.Cost, r.ProjectDir, r.Timestamp,
		)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}

	id, err := execInsert()
	if err != nil {
		id, err = execInsert()
		if err != nil {
			return 0, err
		}
	}
	return id, nil
}

func (d *Database) QueryByDate(date string) ([]UsageRecord, error) {
	rows, err := d.DB.Query(`
		SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
		FROM token_usage
		WHERE date(timestamp) = date(?)
		ORDER BY timestamp`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

func (d *Database) QueryLastDays(n int) ([]UsageRecord, error) {
	rows, err := d.DB.Query(`
		SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
		FROM token_usage
		WHERE timestamp >= datetime('now', ?)
		ORDER BY timestamp`, fmt.Sprintf("-%d days", n))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

func (d *Database) QueryByMonth(month string) ([]UsageRecord, error) {
	rows, err := d.DB.Query(`
		SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
		FROM token_usage
		WHERE strftime('%Y-%m', timestamp) = ?
		ORDER BY timestamp`, month)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

func (d *Database) QueryAll() ([]UsageRecord, error) {
	rows, err := d.DB.Query(`
		SELECT id, session_id, model_name, input_tokens, output_tokens, output_tokens_cached, cost, project_dir, timestamp, created_at
		FROM token_usage
		ORDER BY timestamp`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanRecords(rows)
}

func (d *Database) SumCostByDate(date string) (float64, error) {
	var total sql.NullFloat64
	err := d.DB.QueryRow(`
		SELECT COALESCE(SUM(cost), 0.0)
		FROM token_usage
		WHERE date(timestamp) = date(?)`, date).Scan(&total)
	return total.Float64, err
}

func (d *Database) SumCostByMonth(month string) (float64, error) {
	var total sql.NullFloat64
	err := d.DB.QueryRow(`
		SELECT COALESCE(SUM(cost), 0.0)
		FROM token_usage
		WHERE strftime('%Y-%m', timestamp) = ?`, month).Scan(&total)
	return total.Float64, err
}

func (d *Database) DeleteOlderThan(days int) (int64, error) {
	result, err := d.DB.Exec(`
		DELETE FROM token_usage
		WHERE date(timestamp) < date('now', ?)`, fmt.Sprintf("-%d days", days))
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (d *Database) CheckIntegrity() error {
	var result string
	err := d.DB.QueryRow("PRAGMA integrity_check").Scan(&result)
	if err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity check failed: %s", result)
	}
	return nil
}

func scanRecords(rows *sql.Rows) ([]UsageRecord, error) {
	var records []UsageRecord
	for rows.Next() {
		var r UsageRecord
		if err := rows.Scan(
			&r.ID, &r.SessionID, &r.ModelName,
			&r.InputTokens, &r.OutputTokens, &r.OutputTokensCached, &r.Cost,
			&r.ProjectDir, &r.Timestamp, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		records = append(records, r)
	}
	return records, rows.Err()
}
