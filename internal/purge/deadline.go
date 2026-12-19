package purge

import (
	"context"
	"time"

	"github.com/radityaaa43/platform-video/internal/db"
)

// A published Video Version's file must be Purged within DeadlineAfter of its first Post going live (the Purge Deadline, ADR-0007). The
// reminder of day 5 leaves two days to do it.
const (
	DeadlineAfter = 7 * 24 * time.Hour
	day5After     = 5 * 24 * time.Hour
)

// Stages of a Purge Deadline reminder.
const (
	StageDay5    = "day_5"
	StageOverdue = "overdue"
)

// Deadline is the Purge Deadline of a Video Version whose first Post went live at firstLive.
func Deadline(firstLive time.Time) time.Time { return firstLive.Add(DeadlineAfter) }

// SweepDeadlines tells every Agency Admin about each Video Version that is not Purged and whose first Post went live five days ago or
// more: stage day_5, or overdue once the Purge Deadline has passed. A person is told once per Video Version and stage, so the sweep is safe
// to run as often as wanted. It never deletes anything. now is passed in so a test fixes the time.
func (s *Service) SweepDeadlines(ctx context.Context, now time.Time) error {
	q := db.New(s.Pool)
	due, err := q.ListVideoVersionsPastDay5(ctx, ts(now.Add(-day5After)))
	if err != nil {
		return err
	}
	for _, d := range due {
		stage := StageDay5
		if !now.Before(Deadline(d.FirstLiveAt.Time)) {
			stage = StageOverdue
		}
		if _, err := q.NotifyAgencyAdminsOfPurgeDeadline(ctx, db.NotifyAgencyAdminsOfPurgeDeadlineParams{BrandID: d.BrandID, VideoVersionID: d.ID, Stage: stage}); err != nil {
			return err
		}
	}
	return nil
}
