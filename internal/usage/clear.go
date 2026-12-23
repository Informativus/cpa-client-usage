package usage

import "time"

// Clear deletes usage history atomically, retaining identity, remarks and configuration.
func (s *Store) Clear() (int64, error) { return s.clearBefore(time.Now().UTC()) }

func (s *Store) clearBefore(at time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var removed int64
	if s.dailyZone != nil {
		if err = tx.QueryRow("SELECT COALESCE(SUM(calls),0) FROM daily_usage").Scan(&removed); err != nil {
			return 0, err
		}
		if _, err = tx.Exec("DELETE FROM daily_usage; DELETE FROM recent_executions; DELETE FROM quota_samples"); err != nil {
			return 0, err
		}
	} else {
		result, e := tx.Exec("DELETE FROM events")
		if e != nil {
			return 0, e
		}
		if removed, e = result.RowsAffected(); e != nil {
			return 0, e
		}
	}
	if _, err = tx.Exec("UPDATE clients SET first_seen=0,last_seen=0"); err != nil {
		return 0, err
	}
	cutoff := at.UnixNano()
	if cutoff < s.clearedBefore.Load() {
		cutoff = s.clearedBefore.Load()
	}
	if _, err = tx.Exec("INSERT INTO metadata(key,value) VALUES('cleared_before',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", cutoff); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	s.clearedBefore.Store(cutoff)
	return removed, nil
}
