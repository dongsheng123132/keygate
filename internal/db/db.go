package db

import (
	"database/sql"
	"time"

	_ "modernc.org/sqlite"
)

type DB struct {
	*sql.DB
}

type Key struct {
	ID        int64
	Key       string
	Name      string
	Balance   float64 // USD remaining
	Used      float64 // USD used total
	RPM       int     // requests per minute limit, 0 = unlimited
	Enabled   bool
	CreatedAt time.Time
}

type Code struct {
	ID        int64
	Code      string
	Amount    float64
	Used      bool
	UsedBy    string
	UsedAt    *time.Time
	CreatedAt time.Time
}

type Log struct {
	ID           int64
	KeyID        int64
	Model        string
	PromptTokens int
	CompTokens   int
	Cost         float64
	CreatedAt    time.Time
}

func Init(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	d := &DB{sqldb}
	return d, d.migrate()
}

func (d *DB) migrate() error {
	_, err := d.Exec(`
	CREATE TABLE IF NOT EXISTS keys (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		key        TEXT UNIQUE NOT NULL,
		name       TEXT NOT NULL DEFAULT '',
		balance    REAL NOT NULL DEFAULT 0,
		used       REAL NOT NULL DEFAULT 0,
		rpm        INTEGER NOT NULL DEFAULT 0,
		enabled    INTEGER NOT NULL DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS codes (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		code       TEXT UNIQUE NOT NULL,
		amount     REAL NOT NULL,
		used       INTEGER NOT NULL DEFAULT 0,
		used_by    TEXT DEFAULT '',
		used_at    DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS logs (
		id             INTEGER PRIMARY KEY AUTOINCREMENT,
		key_id         INTEGER NOT NULL,
		model          TEXT NOT NULL,
		prompt_tokens  INTEGER NOT NULL DEFAULT 0,
		comp_tokens    INTEGER NOT NULL DEFAULT 0,
		cost           REAL NOT NULL DEFAULT 0,
		created_at     DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_logs_key_id ON logs(key_id);
	CREATE INDEX IF NOT EXISTS idx_logs_created ON logs(created_at);
	`)
	return err
}

// ── Key operations ────────────────────────────────────────────

// GetKeyByValue returns a key for authentication. Disabled keys are rejected.
func (d *DB) GetKeyByValue(key string) (*Key, error) {
	row := d.QueryRow(`SELECT id, key, name, balance, used, rpm, enabled, created_at FROM keys WHERE key = ?`, key)
	k, err := scanKey(row)
	if err != nil {
		return nil, err
	}
	if !k.Enabled {
		return nil, sql.ErrNoRows
	}
	return k, nil
}

func (d *DB) GetKey(id int64) (*Key, error) {
	row := d.QueryRow(`SELECT id, key, name, balance, used, rpm, enabled, created_at FROM keys WHERE id = ?`, id)
	return scanKey(row)
}

func (d *DB) CreateKey(key, name string, balance float64, rpm int) (*Key, error) {
	res, err := d.Exec(`INSERT INTO keys (key, name, balance, rpm) VALUES (?, ?, ?, ?)`, key, name, balance, rpm)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return d.GetKey(id)
}

func (d *DB) ListKeys() ([]Key, error) {
	rows, err := d.Query(`SELECT id, key, name, balance, used, rpm, enabled, created_at FROM keys ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var keys []Key
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		keys = append(keys, *k)
	}
	return keys, nil
}

func (d *DB) UpdateKey(id int64, name string, balance float64, rpm int, enabled bool) error {
	_, err := d.Exec(`UPDATE keys SET name=?, balance=?, rpm=?, enabled=? WHERE id=?`, name, balance, rpm, enabled, id)
	return err
}

func (d *DB) DeleteKey(id int64) error {
	_, err := d.Exec(`DELETE FROM keys WHERE id=?`, id)
	return err
}

func (d *DB) DeductBalance(id int64, cost float64) error {
	_, err := d.Exec(`UPDATE keys SET balance = balance - ?, used = used + ? WHERE id = ?`, cost, cost, id)
	return err
}

func (d *DB) AddBalance(key string, amount float64) error {
	_, err := d.Exec(`UPDATE keys SET balance = balance + ? WHERE key = ?`, amount, key)
	return err
}

// ── Code operations ───────────────────────────────────────────

func (d *DB) CreateCode(code string, amount float64) (*Code, error) {
	_, err := d.Exec(`INSERT INTO codes (code, amount) VALUES (?, ?)`, code, amount)
	if err != nil {
		return nil, err
	}
	return d.GetCode(code)
}

func (d *DB) GetCode(code string) (*Code, error) {
	row := d.QueryRow(`SELECT id, code, amount, used, used_by, used_at, created_at FROM codes WHERE code = ?`, code)
	return scanCode(row)
}

func (d *DB) ListCodes() ([]Code, error) {
	rows, err := d.Query(`SELECT id, code, amount, used, used_by, used_at, created_at FROM codes ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var codes []Code
	for rows.Next() {
		c, err := scanCode(rows)
		if err != nil {
			return nil, err
		}
		codes = append(codes, *c)
	}
	return codes, nil
}

func (d *DB) UseCode(code, userKey string) (float64, error) {
	now := time.Now()
	res, err := d.Exec(`UPDATE codes SET used=1, used_by=?, used_at=? WHERE code=? AND used=0`, userKey, now, code)
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return 0, sql.ErrNoRows
	}
	c, err := d.GetCode(code)
	if err != nil {
		return 0, err
	}
	return c.Amount, nil
}

// ── Log operations ────────────────────────────────────────────

func (d *DB) CreateLog(keyID int64, model string, prompt, comp int, cost float64) error {
	_, err := d.Exec(`INSERT INTO logs (key_id, model, prompt_tokens, comp_tokens, cost) VALUES (?, ?, ?, ?, ?)`,
		keyID, model, prompt, comp, cost)
	return err
}

type Stats struct {
	TotalKeys    int     `json:"total_keys"`
	TotalCodes   int     `json:"total_codes"`
	UnusedCodes  int     `json:"unused_codes"`
	TotalCost    float64 `json:"total_cost_usd"`
	TotalBalance float64 `json:"total_balance_usd"`
	TodayRequests int    `json:"today_requests"`
	TodayCost    float64 `json:"today_cost_usd"`
}

func (d *DB) GetStats() (*Stats, error) {
	s := &Stats{}
	d.QueryRow(`SELECT COUNT(*) FROM keys`).Scan(&s.TotalKeys)
	d.QueryRow(`SELECT COUNT(*) FROM codes`).Scan(&s.TotalCodes)
	d.QueryRow(`SELECT COUNT(*) FROM codes WHERE used=0`).Scan(&s.UnusedCodes)
	d.QueryRow(`SELECT COALESCE(SUM(used),0), COALESCE(SUM(balance),0) FROM keys`).Scan(&s.TotalCost, &s.TotalBalance)
	d.QueryRow(`SELECT COUNT(*), COALESCE(SUM(cost),0) FROM logs WHERE date(created_at)=date('now')`).Scan(&s.TodayRequests, &s.TodayCost)
	return s, nil
}

// ── Scanners ──────────────────────────────────────────────────

type scanner interface {
	Scan(dest ...any) error
}

func scanKey(s scanner) (*Key, error) {
	k := &Key{}
	err := s.Scan(&k.ID, &k.Key, &k.Name, &k.Balance, &k.Used, &k.RPM, &k.Enabled, &k.CreatedAt)
	return k, err
}

func scanCode(s scanner) (*Code, error) {
	c := &Code{}
	err := s.Scan(&c.ID, &c.Code, &c.Amount, &c.Used, &c.UsedBy, &c.UsedAt, &c.CreatedAt)
	return c, err
}
