package db

import "database/sql"

func migrate(db *sql.DB) error {
	schema := `
	CREATE TABLE IF NOT EXISTS token_usage (
		id                  INTEGER PRIMARY KEY AUTOINCREMENT,
		session_id          TEXT    NOT NULL,
		model_name          TEXT    NOT NULL,
		input_tokens        INTEGER NOT NULL DEFAULT 0,
		output_tokens       INTEGER NOT NULL DEFAULT 0,
		output_tokens_cached INTEGER NOT NULL DEFAULT 0,
		cost                REAL    NOT NULL DEFAULT 0.0,
		project_dir         TEXT,
		timestamp           TEXT    NOT NULL,
		created_at          TEXT    DEFAULT (datetime('now'))
	);

	CREATE INDEX IF NOT EXISTS idx_session   ON token_usage(session_id);
	CREATE INDEX IF NOT EXISTS idx_model     ON token_usage(model_name);
	CREATE INDEX IF NOT EXISTS idx_timestamp ON token_usage(timestamp);
	`
	_, err := db.Exec(schema)
	return err
}
