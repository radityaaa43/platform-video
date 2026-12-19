package publication

import (
	"context"

	"github.com/riverqueue/river"

	"github.com/radityaaa43/platform-video/internal/purge"
)

// PurgeSweepArgs is the River job that reminds the Agency Admins of the Purge Deadlines that are near or past (purge.SweepDeadlines). It is
// unique per hour, and the sweep itself is idempotent, so a repeat or a retry tells nobody twice.
type PurgeSweepArgs struct {
	Hour string `json:"hour"` // YYYY-MM-DDTHH in UTC
}

func (PurgeSweepArgs) Kind() string { return "purge_deadline_sweep" }

func (PurgeSweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: QueueName, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

type purgeSweepWorker struct {
	river.WorkerDefaults[PurgeSweepArgs]
	p *Publisher
}

func (w *purgeSweepWorker) Work(ctx context.Context, _ *river.Job[PurgeSweepArgs]) error {
	return (&purge.Service{Pool: w.p.Pool}).SweepDeadlines(ctx, w.p.now())
}

// EnqueuePurgeSweep queues the hour's sweep. Like the Insights sync it is called by the publisher's sweep loop, not by a River periodic job.
func (p *Publisher) EnqueuePurgeSweep(ctx context.Context) error {
	_, err := p.Client.Insert(ctx, PurgeSweepArgs{Hour: p.now().UTC().Format("2006-01-02T15")}, nil)
	return err
}
