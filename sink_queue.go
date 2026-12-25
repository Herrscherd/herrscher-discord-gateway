package discord

import (
	"context"
	"log/slog"
	"sync"
)

const sinkDrainBudget = 16

type queuedStep struct {
	kind     string
	step     func()
	done     chan struct{}
	lead     chan struct{}
	waiting  bool
	promoted bool
	finished bool
}

type stepQueue struct {
	run     lifetime
	log     *slog.Logger
	prepare func(kind string)

	mu       sync.Mutex
	jobs     []*queuedStep
	draining bool
}

func (q *stepQueue) submit(ctx context.Context, kind string, step func()) error {
	job := &queuedStep{kind: kind, step: step, done: make(chan struct{}), lead: make(chan struct{}, 1), waiting: true}
	q.mu.Lock()
	q.jobs = append(q.jobs, job)
	leads := !q.draining
	q.draining = true
	q.mu.Unlock()
	if leads && q.drain(ctx, job) {
		return q.stoppedOutcome(ctx, job)
	}
	return q.await(ctx, job)
}

func (q *stepQueue) dispatch(ctx context.Context, kind string, step func()) {
	if err := q.submit(ctx, kind, step); err != nil {
		q.log.Debug("sink waiter gave up, its step still runs in order", "step", kind, "err", err)
	}
}

func (q *stepQueue) await(ctx context.Context, job *queuedStep) error {
	for {
		select {
		case <-job.done:
			return nil
		case <-job.lead:
			q.mu.Lock()
			job.promoted = false
			finished := job.finished
			q.mu.Unlock()
			if finished {
				return nil
			}
			if q.drain(ctx, job) {
				return q.stoppedOutcome(ctx, job)
			}
		case <-ctx.Done():
			if q.leave(job) {
				return nil
			}
			return ctx.Err()
		}
	}
}

func (q *stepQueue) stoppedOutcome(ctx context.Context, job *queuedStep) error {
	q.mu.Lock()
	finished := job.finished
	q.mu.Unlock()
	if finished {
		return nil
	}
	return ctx.Err()
}

func (q *stepQueue) leave(job *queuedStep) bool {
	q.mu.Lock()
	job.waiting = false
	finished := job.finished
	pending := job.promoted && !finished
	job.promoted = false
	q.mu.Unlock()
	if pending {
		<-job.lead
		q.handOff()
	}
	return finished
}

func (q *stepQueue) drain(ctx context.Context, own *queuedStep) bool {
	clean := false
	defer func() {
		if !clean {
			q.abort()
		}
	}()
	for range sinkDrainBudget {
		if ctx.Err() != nil {
			q.stepDown(own)
			clean = true
			return true
		}
		job := q.take()
		if job == nil {
			clean = true
			return false
		}
		q.execute(job)
	}
	q.handOff()
	clean = true
	return false
}

func (q *stepQueue) stepDown(own *queuedStep) {
	q.mu.Lock()
	own.waiting = false
	q.mu.Unlock()
	q.handOff()
}

func (q *stepQueue) take() *queuedStep {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.jobs) == 0 {
		q.draining = false
		return nil
	}
	return q.pop()
}

func (q *stepQueue) handOff() {
	clean := false
	defer func() {
		if !clean {
			q.abort()
		}
	}()
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.draining = false
			q.mu.Unlock()
			clean = true
			return
		}
		head := q.jobs[0]
		if head.waiting {
			head.promoted = true
			head.lead <- struct{}{}
			q.mu.Unlock()
			clean = true
			return
		}
		q.pop()
		q.mu.Unlock()
		q.execute(head)
	}
}

func (q *stepQueue) abort() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, job := range q.jobs {
		q.log.Warn("sink step dropped after a panic", "step", job.kind)
		q.settleLocked(job)
	}
	q.jobs = nil
	q.draining = false
}

func (q *stepQueue) pop() *queuedStep {
	job := q.jobs[0]
	q.jobs[0] = nil
	q.jobs = q.jobs[1:]
	return job
}

func (q *stepQueue) execute(job *queuedStep) {
	defer q.settle(job)
	if q.run().Err() != nil {
		q.log.Debug("sink step dropped, lifetime ended", "step", job.kind)
		return
	}
	q.prepare(job.kind)
	job.step()
}

func (q *stepQueue) settle(job *queuedStep) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.settleLocked(job)
}

func (q *stepQueue) settleLocked(job *queuedStep) {
	if job.finished {
		return
	}
	job.finished = true
	close(job.done)
}
