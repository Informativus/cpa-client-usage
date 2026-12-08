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
			s.pruneExpired(ctx, time.Now().UTC().AddDate(0, 0, -days))
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *Store) pruneBatch(ctx context.Context, cutoff time.Time) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dailyZone != nil {
		// Retain complete calendar days and report the number of expired executions.
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return 0, err
		}
		defer tx.Rollback()
		bound := dayStart(cutoff, s.dailyZone).UnixMilli()
		var count int64
		if err = tx.QueryRowContext(ctx, "SELECT COALESCE(SUM(calls),0) FROM daily_usage WHERE at<?", bound).Scan(&count); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, "DELETE FROM daily_usage WHERE at<?", bound); err != nil {
			return 0, err
		}
		return count, tx.Commit()
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM events WHERE id IN (
		SELECT id FROM events WHERE at<? ORDER BY at LIMIT ?
	)`, cutoff.UnixMilli(), retentionBatch)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func (s *Store) pruneExpired(ctx context.Context, cutoff time.Time) {
	for ctx.Err() == nil {
		removed, err := s.pruneBatch(ctx, cutoff)
		if err != nil {
			if ctx.Err() == nil {
				s.retention.errors.Add(1)
			}
			return
		}
		s.retention.pruned.Add(removed)
		if s.dailyZone != nil || removed < retentionBatch {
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
