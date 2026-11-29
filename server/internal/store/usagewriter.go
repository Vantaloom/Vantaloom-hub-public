package store

import (
	"context"
	"log"
	"time"

	"github.com/vantaloom/hub/internal/models"
)

const (
	usageWriterBufferCap = 1024
	usageWriterBatchSize = 100
	usageWriterFlushTick = 1 * time.Second
)

// UsageWriter buffers usage records and flushes them to the store in batches off
// the request hot path. Create it with NewUsageWriter and run Start(ctx).
type UsageWriter struct {
	store *Store
	ch    chan models.UsageRecord
}

// NewUsageWriter creates a usage writer bound to the given store.
func NewUsageWriter(s *Store) *UsageWriter {
	return &UsageWriter{
		store: s,
		ch:    make(chan models.UsageRecord, usageWriterBufferCap),
	}
}

// Enqueue queues a usage record for async insertion. It never blocks: if the
// buffer is full it falls back to a synchronous insert (best-effort, logged on
// error) so metering is never silently lost under burst.
func (w *UsageWriter) Enqueue(r models.UsageRecord) {
	select {
	case w.ch <- r:
	default:
		if err := w.store.InsertUsageRecord(r); err != nil {
			log.Printf("[usage-writer] buffer full, sync insert failed: %v", err)
		}
	}
}

// Start runs the background drain loop until ctx is cancelled, flushing buffered
// records every tick or once the batch size is reached, then doing a final flush.
func (w *UsageWriter) Start(ctx context.Context) {
	ticker := time.NewTicker(usageWriterFlushTick)
	defer ticker.Stop()

	buf := make([]models.UsageRecord, 0, usageWriterBatchSize)
	flush := func() {
		if len(buf) == 0 {
			return
		}
		if err := w.store.InsertUsageRecords(buf); err != nil {
			log.Printf("[usage-writer] batch insert failed (%d records): %v", len(buf), err)
		}
		buf = buf[:0]
	}

	for {
		select {
		case <-ctx.Done():
			// Drain anything still queued, then final flush.
			for {
				select {
				case r := <-w.ch:
					buf = append(buf, r)
					if len(buf) >= usageWriterBatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case r := <-w.ch:
			buf = append(buf, r)
			if len(buf) >= usageWriterBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}
