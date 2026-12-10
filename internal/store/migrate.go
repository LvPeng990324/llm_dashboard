package store

import "database/sql"

// api_keys：对外签发的调用凭证，按请求次数计费。
// request_limit<=0 表示不限次数；expires_at 为空表示永不过期。
const schema = `
CREATE TABLE IF NOT EXISTS api_keys (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL DEFAULT '',
  key TEXT NOT NULL UNIQUE,
  request_limit INTEGER NOT NULL DEFAULT 0,
  used_count INTEGER NOT NULL DEFAULT 0,
  expires_at DATETIME,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_keys_created ON api_keys(created_at DESC);
CREATE TABLE IF NOT EXISTS key_templates (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  request_limit INTEGER NOT NULL DEFAULT 0,
  ttl_seconds INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS channels (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL,
  base_url TEXT NOT NULL,
  api_key TEXT NOT NULL,
  system_prompt TEXT NOT NULL DEFAULT '',
  priority INTEGER NOT NULL DEFAULT 0,
  enabled INTEGER NOT NULL DEFAULT 1,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS channel_models (
  channel_id INTEGER NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
  model TEXT NOT NULL,
  model_alias TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (channel_id, model)
);
CREATE TABLE IF NOT EXISTS request_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  request_id TEXT NOT NULL,
  key_id INTEGER,
  key_name TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL DEFAULT '',
  stream INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT '',
  http_status INTEGER,
  error TEXT NOT NULL DEFAULT '',
  latency_ms INTEGER NOT NULL DEFAULT 0,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_logs_created ON request_logs(created_at DESC);
`

func migrate(db *sql.DB) error {
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	// 后续新增的列，逐列幂等补齐
	if err := ensureColumn(db, "channel_models", "model_alias", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := ensureColumn(db, "channels", "system_prompt", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	// 模板有效期从「天」改为「秒」：旧表若还是 expires_in_days，补列并按 1 天 = 86400 秒换算一次。
	if err := ensureColumn(db, "key_templates", "ttl_seconds", "INTEGER NOT NULL DEFAULT 0"); err != nil {
		return err
	}
	if hasColumn(db, "key_templates", "expires_in_days") {
		_, err := db.Exec(`UPDATE key_templates SET ttl_seconds = expires_in_days * 86400 WHERE ttl_seconds = 0`)
		return err
	}
	return nil
}

// hasColumn 报告 table 是否已有 column；表不存在返回 false。
func hasColumn(db *sql.DB, table, column string) bool {
	rows, err := db.Query(`SELECT name FROM pragma_table_info('` + table + `')`)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return false
		}
		if name == column {
			return true
		}
	}
	return false
}

func ensureColumn(db *sql.DB, table, column, ddl string) error {
	if hasColumn(db, table, column) {
		return nil
	}
	_, err := db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + ddl)
	return err
}
