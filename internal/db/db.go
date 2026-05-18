package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Database struct {
	*sql.DB
}

func getDBPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, ".config/opencode/plugins-data/token-monitor", "token_usage.db"), nil
}

func Open() (*Database, error) {
	dbPath, err := getDBPath()
	if err != nil {
		return nil, err
	}
	return OpenAt(dbPath)
}

func OpenAt(dbPath string) (*Database, error) {
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create db dir: %w", err)
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open db: %w", err)
	}

	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA cache_size=-8000",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA busy_timeout=3000",
		"PRAGMA foreign_keys=ON",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, fmt.Errorf("pragma %s: %w", p, err)
		}
	}

	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}

	os.Chmod(dbPath, 0600)

	// Check database integrity; attempt recovery if corrupted
	if err := checkIntegrity(db); err != nil {
		db.Close()
		recoverErr := recoverCorruptedDB(dbPath)
		if recoverErr != nil {
			return nil, fmt.Errorf("integrity check failed and recovery also failed: %v (original: %w)", recoverErr, err)
		}
		// Re-open after recovery
		return OpenAt(dbPath)
	}

	return &Database{db}, nil
}

func checkIntegrity(db *sql.DB) error {
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("integrity query: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check: %s", result)
	}
	return nil
}

func recoverCorruptedDB(dbPath string) error {
	dir := filepath.Dir(dbPath)
	backupName := fmt.Sprintf("token_usage.db.corrupt.%d", time.Now().Unix())
	backupPath := filepath.Join(dir, backupName)

	if err := os.Rename(dbPath, backupPath); err != nil {
		return fmt.Errorf("backup corrupted db: %w", err)
	}

	// Remove WAL and SHM files if they exist
	for _, ext := range []string{"-wal", "-shm"} {
		if err := os.Remove(dbPath + ext); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %s file: %w", ext, err)
		}
	}

	_ = WriteErrorLog(fmt.Sprintf(
		"数据库文件损坏 —— %s 已备份为 %s，已创建新数据库",
		dbPath, backupName,
	))

	return nil
}

func WriteErrorLog(msg string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	logPath := filepath.Join(home, ".config/opencode/plugins-data/token-monitor", "error.log")
	logDir := filepath.Dir(logPath)
	os.MkdirAll(logDir, 0700)

	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = f.WriteString(fmt.Sprintf("[%s] [ERROR] %s\n", time.Now().UTC().Format(time.RFC3339), msg))
	return err
}

func (d *Database) Close() error {
	return d.DB.Close()
}
