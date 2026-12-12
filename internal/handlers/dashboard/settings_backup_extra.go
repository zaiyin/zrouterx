// 9RouterX — source port and modifications by https://github.com/yanstd888/ — https://t.me/aiclub_id
// ZRouterX — fork of 9RouterX by yanstd888 (https://github.com/yanstd888/9routerx), maintained by zaiyin (https://github.com/zaiyin/zrouterx)
package dashboard

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"

	json "encoding/json/v2"
)

// Backup coverage extension (serenhope 3309112 + key groups 90f2e89, batch 8).
//
// The historical export carried only four kv scopes (modelAliases,
// customModels, mitmAlias, pricing) and none of the policy tables, so a
// restore silently lost every other kv scope (disabledModels,
// syncedModels, modelDeprecations, autoBackup config, …), the plans, the
// key groups (teams + billing assignment) and the log tables. The export
// now carries:
//
//   - kv: EVERY scope as scope → key → value. The autoBackup remote
//     credentials are redacted, matching stripSecretSettings: a backup file
//     must not become a second copy of the Telegram/GitHub tokens.
//   - plans, teams, apiKeyBillingTeams: the policy/group tables, so a
//     restored key keeps its group and the group's shared cap.
//   - logs: auditLog, securityLog, guardrail_logs, newest
//     backupLogRowCap rows each. The usage ledger (usageHistory) is NOT
//     exported: it is billing data measured in tens of MB of JSON, and the
//     SQLite file itself (auto-backup / pre-restore snapshot) is its backup.
//
// Restore is presence-gated per section: a section absent from the payload
// (an older backup) leaves the live table untouched, exactly as before.
// A present section replaces the table inside the same wipe transaction,
// and validateImportPayload still runs before anything is touched.

// backupLogRowCap bounds each exported log table.
const backupLogRowCap = 10000

// backupExtraTables are the policy/group tables carried verbatim.
var backupExtraTables = []string{"plans", "teams", "apiKeyBillingTeams"}

// backupLogTables are the log tables carried newest-first, capped.
var backupLogTables = []string{"auditLog", "securityLog", "guardrail_logs"}

// tableExists reports whether a table is present (older databases may not
// have grown every table yet).
func tableExists(db queryer, table string) bool {
	var name string
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
	return err == nil && name == table
}

// exportBackupExtra fills the kv-all-scopes, policy/group and log sections.
func exportBackupExtra(db queryer, out *databaseExport) error {
	out.KV = map[string]map[string]any{}
	rows, err := db.Query(`SELECT scope, key, value FROM kv`)
	if err != nil {
		return fmt.Errorf("export kv all scopes: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var scope, key, value string
		if err := rows.Scan(&scope, &key, &value); err != nil {
			return err
		}
		if out.KV[scope] == nil {
			out.KV[scope] = map[string]any{}
		}
		out.KV[scope][key] = redactKVValue(scope, key, parseJSONValue(value, value))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, table := range backupExtraTables {
		if !tableExists(db, table) {
			continue
		}
		rows, err := selectRows(db, `SELECT * FROM `+table)
		if err != nil {
			return fmt.Errorf("export %s: %w", table, err)
		}
		switch table {
		case "plans":
			out.Plans = rows
		case "teams":
			out.Teams = rows
		case "apiKeyBillingTeams":
			out.APIKeyBillingTeams = rows
		}
	}
	out.Logs = map[string][]map[string]any{}
	for _, table := range backupLogTables {
		if !tableExists(db, table) {
			continue
		}
		rows, err := selectRows(db, fmt.Sprintf(
			`SELECT * FROM %s ORDER BY rowid DESC LIMIT %d`, table, backupLogRowCap))
		if err != nil {
			return fmt.Errorf("export log %s: %w", table, err)
		}
		out.Logs[table] = rows
	}
	return nil
}

// redactKVValue strips the autoBackup remote credentials from an exported
// kv value. Everything else travels verbatim.
func redactKVValue(scope, key string, value any) any {
	if scope != "autoBackup" || key != "config" {
		return value
	}
	m, ok := value.(map[string]any)
	if !ok {
		return value
	}
	remote, ok := m["remote"].(map[string]any)
	if !ok {
		return value
	}
	for _, secret := range []string{"telegramToken", "githubToken"} {
		if _, present := remote[secret]; present {
			remote[secret] = ""
		}
	}
	return m
}

// importBackupExtra restores the sections exportBackupExtra wrote, each only
// when present in the payload. It runs inside the import wipe transaction.
func importBackupExtra(tx *sql.Tx, payload map[string]any) error {
	if kvRaw, present := payload["kv"]; present {
		if kv, ok := kvRaw.(map[string]any); ok {
			if _, err := tx.Exec(`DELETE FROM kv`); err != nil {
				return err
			}
			for scope, keysRaw := range kv {
				keys, ok := keysRaw.(map[string]any)
				if !ok {
					continue
				}
				for key, value := range keys {
					b, err := json.Marshal(value)
					if err != nil {
						continue
					}
					if _, err := tx.Exec(
						`INSERT OR REPLACE INTO kv(scope, key, value) VALUES(?, ?, ?)`,
						scope, key, string(b)); err != nil {
						return err
					}
				}
			}
		}
	}
	for _, table := range backupExtraTables {
		raw, present := payload[table]
		if !present {
			continue
		}
		if err := restoreTableRows(tx, table, raw); err != nil {
			return err
		}
	}
	if logsRaw, present := payload["logs"]; present {
		if logs, ok := logsRaw.(map[string]any); ok {
			for _, table := range backupLogTables {
				raw, present := logs[table]
				if !present {
					continue
				}
				if err := restoreTableRows(tx, table, raw); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// restoreTableRows replaces one table with the payload rows, inserting only
// columns the live schema has (a backup from a newer build must not fail on
// a column this build has not grown, and vice versa).
func restoreTableRows(tx *sql.Tx, table string, raw any) error {
	if !tableExists(tx, table) {
		return nil
	}
	rows, ok := raw.([]any)
	if !ok {
		return nil
	}
	cols, err := tableColumns(tx, table)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
		return err
	}
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		names := make([]string, 0, len(cols))
		for _, col := range cols {
			if _, present := row[col]; present {
				names = append(names, col)
			}
		}
		if len(names) == 0 {
			continue
		}
		sort.Strings(names)
		placeholders := make([]string, len(names))
		args := make([]any, len(names))
		for i, name := range names {
			placeholders[i] = "?"
			args[i] = row[name]
		}
		stmt := fmt.Sprintf(`INSERT OR REPLACE INTO %s(%s) VALUES(%s)`,
			table, strings.Join(names, ", "), strings.Join(placeholders, ", "))
		if _, err := tx.Exec(stmt, args...); err != nil {
			return fmt.Errorf("restore %s: %w", table, err)
		}
	}
	return nil
}

func tableColumns(tx *sql.Tx, table string) ([]string, error) {
	rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}
