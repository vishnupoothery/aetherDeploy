// Package queue implements an in-memory worker queue for deployment jobs.
// Job state is durable in SQLite via the deployments table; the in-memory
// structures only carry live work.
package queue

import (
	"context"
	"log/slog"
	"sync"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

// Job is a queued unit of work.
type Job struct {
	ID         int64
	Deployment *domain.Deployment
	Project    *domain.Project
	Attempt    int
}

// Handler executes a job. It must set a terminal status on the deployment
// before returning.
type Handler func(ctx context.Context, job *Job) error

// Queue is a FIFO worker pool with graceful cancellation.
type Queue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	jobs   []*Job
	active map[int64]*runningJob
	wg     sync.WaitGroup

	workers int
	handler Handler
	log     *slog.Logger
	// shutdown marks Stop() having been called.
	shutdown bool
}

type runningJob struct {
	cancel context.CancelFunc
	job    *Job
}

// New creates a queue with n workers executing the given handler.
func New(n int, log *slog.Logger, handler Handler) *Queue {
	q := &Queue{workers: n, handler: handler, log: log, active: map[int64]*runningJob{}}
	q.cond = sync.NewCond(&q.mu)
	return q
}

// Enqueue adds a job to the tail of the queue.
func (q *Queue) Enqueue(job *Job) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shutdown {
		q.log.Warn("enqueue after shutdown rejected", "job", job.ID)
		return
	}
	q.jobs = append(q.jobs, job)
	q.cond.Signal()
}

// Len returns the number of queued (not running) jobs.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.jobs)
}

// Running reports how many jobs are currently executing.
func (q *Queue) Running() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.active)
}

// Cancel requests cancellation of a running job by deployment id.
func (q *Queue) Cancel(deploymentID int64) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	rj, ok := q.active[deploymentID]
	if !ok {
		return false
	}
	rj.cancel()
	return true
}

// Start launches the worker goroutines.
func (q *Queue) Start() {
	for i := 0; i < q.workers; i++ {
		q.wg.Add(1)
		go q.worker()
	}
}

// Stop gracefully drains the queue: running jobs get cancellation and
// remaining queued jobs are abandoned (they can be requeued later).
func (q *Queue) Stop(ctx context.Context) {
	q.mu.Lock()
	q.shutdown = true
	running := make([]*runningJob, 0, len(q.active))
	for _, rj := range q.active {
		running = append(running, rj)
	}
	q.cond.Broadcast()
	q.mu.Unlock()

	for _, rj := range running {
		rj.cancel()
	}
	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		q.log.Warn("queue drain interrupted by context", "err", ctx.Err())
	}
}

func (q *Queue) worker() {
	defer q.wg.Done()
	for {
		job := q.dequeue()
		if job == nil {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.mu.Lock()
		q.active[job.Deployment.ID] = &runningJob{cancel: cancel, job: job}
		q.mu.Unlock()

		if err := q.handler(ctx, job); err != nil {
			q.log.Error("job handler error", "deployment", job.Deployment.ID, "err", err)
		}

		q.mu.Lock()
		delete(q.active, job.Deployment.ID)
		q.mu.Unlock()
		cancel()
	}
}

func (q *Queue) dequeue() *Job {
	q.mu.Lock()
	defer q.mu.Unlock()
	for {
		if q.shutdown {
			return nil
		}
		if len(q.jobs) > 0 {
			job := q.jobs[0]
			q.jobs = q.jobs[1:]
			return job
		}
		q.cond.Wait()
	}
}
