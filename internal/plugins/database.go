package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	sql "github.com/ncruces/go-sqlite3"
)

// One connection per job. Never accept a filename, URI or extension from Lua.
func (r request) database(ctx context.Context, dir string) (string, error) {
	var q struct {
		SQL    string
		Params []any
	}
	if !packageName.MatchString(r.Owner) || len(r.Value) > 64<<10 || json.Unmarshal(r.Value, &q) != nil || strings.ContainsRune(q.SQL, 0) || len(q.SQL) > 8192 || len(q.Params) > 64 || (r.Path != "query" && r.Path != "exec") {
		return "", fmt.Errorf("invalid database request")
	}
	base := filepath.Join(dir, "plugin-db")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	file := filepath.Join(base, fmt.Sprintf("%x.sqlite", sha256.Sum256([]byte(r.Owner))))
	db, err := sql.Open(file)
	if err != nil {
		return "", err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	db.SetInterrupt(ctx)
	db.HardHeapLimit(16 << 20)
	db.Limit(sql.LIMIT_LENGTH, 64<<10)
	db.Limit(sql.LIMIT_COLUMN, 64)
	db.Limit(sql.LIMIT_ATTACHED, 0)
	db.Limit(sql.LIMIT_VARIABLE_NUMBER, 64)
	if err = db.Exec("PRAGMA busy_timeout=500; PRAGMA trusted_schema=OFF; PRAGMA temp_store=MEMORY; PRAGMA max_page_count=1024; PRAGMA foreign_keys=ON"); err != nil {
		return "", err
	}
	if err = db.SetAuthorizer(func(op sql.AuthorizerActionCode, _, fn, schema, _ string) sql.AuthorizerReturnCode {
		if schema != "" && schema != "main" {
			return sql.AUTH_DENY
		}
		switch op {
		case sql.AUTH_SELECT, sql.AUTH_READ, sql.AUTH_UPDATE, sql.AUTH_INSERT, sql.AUTH_DELETE, sql.AUTH_CREATE_TABLE, sql.AUTH_CREATE_INDEX, sql.AUTH_DROP_TABLE, sql.AUTH_DROP_INDEX, sql.AUTH_ALTER_TABLE, sql.AUTH_RECURSIVE:
			return sql.AUTH_OK
		case sql.AUTH_FUNCTION:
			switch strings.ToLower(fn) {
			case "count", "sum", "min", "max", "avg", "coalesce", "ifnull", "length", "lower", "upper", "substr", "round", "abs", "datetime", "unixepoch", "date", "time", "strftime", "like", "glob", "typeof", "trim", "replace", "printf", "sqlite_rename_table", "sqlite_rename_column", "sqlite_rename_test", "sqlite_rename_quotefix":
				return sql.AUTH_OK
			}
		}
		return sql.AUTH_DENY
	}); err != nil {
		return "", err
	}
	stmt, tail, err := db.Prepare(q.SQL)
	if err != nil {
		return "", err
	}
	if stmt == nil {
		return "", fmt.Errorf("missing SQL statement")
	}
	defer stmt.Close()
	if strings.TrimSpace(tail) != "" || stmt.BindCount() != len(q.Params) {
		return "", fmt.Errorf("expected one statement with matching parameters")
	}
	for i, p := range q.Params {
		switch v := p.(type) {
		case string:
			err = stmt.BindText(i+1, v)
		case bool:
			err = stmt.BindBool(i+1, v)
		case float64:
			err = stmt.BindFloat(i+1, v)
		case nil:
			err = stmt.BindNull(i + 1)
		default:
			return "", fmt.Errorf("expected scalar SQL parameters")
		}
		if err != nil {
			return "", err
		}
	}
	if r.Path == "exec" {
		if stmt.ColumnCount() != 0 {
			return "", fmt.Errorf("exec must not return rows")
		}
		if err = stmt.Exec(); err != nil {
			return "", err
		}
		return fmt.Sprintf(`{"changes":%d,"lastInsertRowId":%d}`, db.Changes(), db.LastInsertRowID()), nil
	}
	if !stmt.ReadOnly() || stmt.ColumnCount() == 0 {
		return "", fmt.Errorf("expected read-only query")
	}
	rows := []json.RawMessage{}
	size := 0
	for stmt.Step() {
		row := map[string]any{}
		for i := 0; i < stmt.ColumnCount(); i++ {
			key := stmt.ColumnName(i)
			switch stmt.ColumnType(i) {
			case sql.INTEGER:
				row[key] = stmt.ColumnInt64(i)
			case sql.FLOAT:
				row[key] = stmt.ColumnFloat(i)
			case sql.TEXT:
				row[key] = stmt.ColumnText(i)
			case sql.BLOB:
				return "", fmt.Errorf("blob results unsupported")
			}
		}
		b, e := json.Marshal(row)
		if e != nil {
			return "", e
		}
		size += len(b) + 1
		if size > 65534 || len(rows) >= 256 {
			return "", fmt.Errorf("query exceeds result limit")
		}
		rows = append(rows, b)
	}
	if err = stmt.Err(); err != nil {
		return "", err
	}
	b, err := json.Marshal(rows)
	return string(b), err
}
