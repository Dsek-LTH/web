package tickets

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Scheduler drives the two time-based steps of a release's lifecycle
// in-process: running the grace-window lottery at opens_at+grace_window, and
// periodically sweeping expired offers so the waitlist keeps advancing.
//
// Every replica runs it. Both steps take the release's row lock and do
// nothing once done, so replicas racing for the same release can't run a
// lottery twice or expire an offer twice. A lottery's timer lives only on
// the replica that created the release (or re-armed it at startup), so the
// sweep also runs any lottery that is due: if that replica stops, another
// runs the lottery within a sweep interval.
type Scheduler struct {
	service *Service
}

func NewScheduler(service *Service) *Scheduler {
	return &Scheduler{service: service}
}

// lotteryRetryDelay is how long to wait before retrying a lottery run that
// failed, e.g. on a transient database error.
const lotteryRetryDelay = 30 * time.Second

// ArmLottery schedules RunLottery to fire when the grace window for this
// release ends, or immediately if that moment has already passed. A failed
// run is retried every lotteryRetryDelay until it succeeds (RunLottery is a
// no-op once the lottery has run, so a retry can never run it twice).
func (s *Scheduler) ArmLottery(release Release) {
	s.armLotteryAfter(release.ID, time.Until(release.LotteryAt()))
}

func (s *Scheduler) armLotteryAfter(releaseID string, delay time.Duration) {
	run := func() {
		err := s.service.RunLottery(context.Background(), releaseID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			slog.Error("tickets: lottery run failed, retrying",
				"release_id", releaseID, "retry_in", lotteryRetryDelay.String(), "err", err)
			s.armLotteryAfter(releaseID, lotteryRetryDelay)
			return
		}
		if err != nil {
			slog.Error("tickets: lottery run failed", "release_id", releaseID, "err", err)
		}
	}

	if delay <= 0 {
		go run()
		return
	}

	time.AfterFunc(delay, run)
}

// RestoreOnStartup re-arms lottery timers for every release whose lottery
// hasn't run yet - necessary because in-process timers don't survive a
// restart.
func (s *Scheduler) RestoreOnStartup(ctx context.Context) error {
	pending, err := s.service.ListScheduledReleases(ctx)
	if err != nil {
		return err
	}
	for _, r := range pending {
		s.ArmLottery(r)
	}
	return nil
}

// RunSweepLoop periodically sweeps expired offers for every release that
// currently has one, until ctx is cancelled.
func (s *Scheduler) RunSweepLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOnce(ctx)
		}
	}
}

func (s *Scheduler) sweepOnce(ctx context.Context) {
	s.runDueLotteries(ctx)

	ids, err := s.service.ListReleaseIDsWithActiveOffers(ctx)
	if err != nil {
		slog.Error("tickets: list releases with active offers", "err", err)
		return
	}
	for _, id := range ids {
		if err := s.service.SweepExpiredOffers(ctx, id); err != nil {
			slog.Error("tickets: offer sweep failed", "release_id", id, "err", err)
		}
	}
}

// runDueLotteries runs every lottery whose time has come but that hasn't
// run, which happens when the replica holding its timer stopped first.
func (s *Scheduler) runDueLotteries(ctx context.Context) {
	pending, err := s.service.ListScheduledReleases(ctx)
	if err != nil {
		slog.Error("tickets: list scheduled releases", "err", err)
		return
	}
	now := time.Now()
	for _, release := range pending {
		if release.LotteryAt().After(now) {
			continue
		}
		if err := s.service.RunLottery(
			ctx,
			release.ID,
		); err != nil &&
			!errors.Is(err, ErrNotFound) {
			slog.Error("tickets: due lottery failed", "release_id", release.ID, "err", err)
		}
	}
}
