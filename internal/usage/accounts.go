package usage

import "database/sql"

// Account resolution is metadata only. Daily buckets retain their original identity
// so learning a link (or finding an ambiguous one) never rewrites usage history.
func (s *Store) prepareAccounts() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var present bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM pragma_table_info('accounts') WHERE name='canonical_id')").Scan(&present); err != nil {
		return err
	}
	if !present {
		if _, err = tx.Exec("ALTER TABLE accounts ADD COLUMN canonical_id TEXT"); err != nil {
			return err
		}
	}
	if _, err = tx.Exec("CREATE INDEX IF NOT EXISTS accounts_resolved ON accounts(COALESCE(canonical_id,id),id)"); err != nil {
		return err
	}
	return tx.Commit()
}

const accountJoin = " JOIN accounts raw ON raw.id=e.account_id JOIN accounts a ON a.id=COALESCE(raw.canonical_id,raw.id)"

// Accept both the current and a previously displayed account ID in filters.
const accountFilter = `e.account_id IN (SELECT id FROM accounts WHERE COALESCE(canonical_id,id)=
	(SELECT COALESCE(canonical_id,id) FROM accounts WHERE id=?))`

func (s *Store) observeAccount(tx *sql.Tx, provider, authID, authIndex string) (string, error) {
	var primary, primaryName string
	if authID != "" || authIndex == "" {
		primary = s.fingerprint("account", provider, authID)
		primaryName = provider + " · " + primary[:8]
		if authID == "" {
			primaryName = "未归属账号"
		}
		_, err := tx.Exec(`INSERT INTO accounts(id,name,canonical_id) VALUES(?,?,?)
			ON CONFLICT(id) DO UPDATE SET canonical_id=excluded.id WHERE accounts.canonical_id IS NOT excluded.id`,
			primary, primaryName, primary)
		if err != nil || authIndex == "" {
			return primary, err
		}
	}

	// Older versions used the same hash domain for an explicit ID and an index.
	// New index-only records have a distinct identity, even when the strings match.
	legacy := s.fingerprint("account", provider, authIndex)
	index := "index:" + legacy
	indexName := provider + " · " + legacy[:8]
	result, err := tx.Exec(`INSERT INTO accounts(id,name,canonical_id) VALUES(?,
		COALESCE((SELECT name FROM accounts WHERE id=? AND canonical_id IS NOT id),?),NULLIF(?,''))
		ON CONFLICT(id) DO UPDATE SET
			canonical_id=CASE WHEN canonical_id IS NULL THEN excluded.canonical_id ELSE accounts.id END,
			name=CASE WHEN canonical_id IS NULL THEN name ELSE ? END
		WHERE excluded.canonical_id IS NOT NULL AND canonical_id IS NOT excluded.canonical_id AND canonical_id IS NOT accounts.id`,
		index, legacy, indexName, primary, indexName)
	if err != nil {
		return "", err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return "", err
	}
	if changed > 0 {
		// Only legacy buckets with no evidence of an explicit ID follow the index.
		if _, err = tx.Exec(`UPDATE accounts SET canonical_id=(SELECT COALESCE(canonical_id,id) FROM accounts WHERE id=?)
			WHERE id=? AND canonical_id IS NOT id`, index, legacy); err != nil {
			return "", err
		}
		if primary != "" {
			// Carry forward a previously synchronized label on the unambiguous index.
			if _, err = tx.Exec(`UPDATE accounts SET name=(SELECT name FROM accounts WHERE id=?)
				WHERE id=? AND name=? AND EXISTS(SELECT 1 FROM accounts WHERE id=? AND canonical_id=? AND name<>?)`,
				index, primary, primaryName, index, primary, indexName); err != nil {
				return "", err
			}
		}
	}
	if primary != "" {
		return primary, nil
	}
	return index, nil
}

func (s *Store) SyncAccounts(entries []AccountInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, a := range entries {
		if a.ID == "" && a.AuthIndex == "" {
			continue
		}
		provider := clean(a.Provider, 120)
		if provider == "" {
			provider = clean(a.Type, 120)
		}
		if provider == "" {
			continue
		}
		id, err := s.observeAccount(tx, provider, a.ID, a.AuthIndex)
		if err != nil {
			return err
		}
		name := clean(a.Label, 80)
		if name == "" {
			name = clean(a.Email, 100)
		}
		if name != "" {
			if _, err = tx.Exec(`UPDATE accounts SET name=? WHERE id=(SELECT COALESCE(canonical_id,id)
				FROM accounts WHERE id=?) AND name<>?`, name, id, name); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
