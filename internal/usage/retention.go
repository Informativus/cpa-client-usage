package usage

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

const retentionBatch = 1000

type retentionWorker struct {
	mu     sync.Mutex
	days   atomic.Int64
	pruned atomic.Int64
	errors atomic.Int64
	cancel context.CancelFunc
	done   chan struct{}
}

// ConfigureRetention changes the optional event cleanup policy. Zero preserves all history.
func (s *Store) ConfigureRetention(days int) {
	w := &s.retention
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.days.Load() == int64(days) {
		return
	}
	if w.cancel != nil {
		w.cancel()
		<-w.done
		w.cancel = nil
		w.done = nil
	}
	w.days.Store(int64(days))
	if days <= 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	w.cancel, w.done = cancel, done
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			now := time.Now()
			cutoff := now.UTC().AddDate(0, 0, -days)
			if s.dailyZone != nil {
				cutoff = s.retentionCutoff(now, days)
			}
			s.pruneExpired(ctx, cutoff)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Store) retentionCutoff(now time.Time, days int) time.Time {
	return calendarDayOffset(now.In(s.dailyZone), -days, s.dailyZone)
}

func (s *Store) pruneBatch(ctx context.Context, cutoff time.Time) (records int64, more bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dailyZone != nil {
		// Limit the write transaction by summary rows, even if a row covers
		// millions of executions. RETURNING counts only the rows removed.
		const pk = "(at,client_id,provider,model,account_id,generate,failed,status)"
		if _, err := s.db.ExecContext(ctx, "DELETE FROM quota_samples WHERE at<?", cutoff.UnixMilli()); err != nil {
			return 0, false, err
		}
		rows, err := s.db.QueryContext(ctx, `DELETE FROM daily_usage WHERE `+pk+` IN (
			SELECT at,client_id,provider,model,account_id,generate,failed,status
			FROM daily_usage WHERE at<? ORDER BY at LIMIT ?
		) RETURNING calls`, dayStart(cutoff, s.dailyZone).UnixMilli(), retentionBatch)
		if err != nil {
			return 0, false, err
		}
		defer rows.Close()
		var buckets int
		for rows.Next() {
			var calls int64
			if err = rows.Scan(&calls); err != nil {
				return 0, false, err
			}
			buckets++
			records += calls
		}
		return records, buckets == retentionBatch, rows.Err()
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE id IN (
		SELECT id FROM events WHERE at<? ORDER BY at LIMIT ?
	)`, cutoff.UnixMilli(), retentionBatch)
	if err != nil {
		return 0, false, err
	}
	records, err = result.RowsAffected()
	return records, records == retentionBatch, err
}

func (s *Store) pruneExpired(ctx context.Context, cutoff time.Time) {
	for ctx.Err() == nil {
		removed, more, err := s.pruneBatch(ctx, cutoff)
		if err != nil {
			if ctx.Err() == nil {
				s.retention.errors.Add(1)
			}
			return
		}
		s.retention.pruned.Add(removed)
		if !more {
			return
		}
		// Let ingestion acquire the writer between cleanup batches.
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
	}
}
