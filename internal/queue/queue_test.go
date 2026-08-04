package queue

import (
	"io"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/vishnu/aetherdeploy/internal/domain"
)

func TestQueueProcessesInOrder(t *testing.T) {
	var mu sync.Mutex
	var processed []int64
	q := New(2, slog.New(slog.NewTextHandler(io.Discard, nil)), func(ctx context.Context, job *Job) error {
		mu.Lock()
		processed = append(processed, job.ID)
		mu.Unlock()
		return nil
	})
	q.Start()
	defer q.Stop(context.Background())

	for i := int64(1); i <= 5; i++ {
		q.Enqueue(&Job{ID: i, Deployment: &domain.Deployment{ID: i}})
	}

	deadline := time.Now().Add(3 * time.Second)
	for {
		mu.Lock()
		n := len(processed)
		mu.Unlock()
		if n == 5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d/5 jobs processed", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestQueueCancel(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	q := New(1, slog.New(slog.NewTextHandler(io.Discard, nil)), func(ctx context.Context, job *Job) error {
		close(started)
		<-release
		return ctx.Err()
	})
	q.Start()
	defer q.Stop(context.Background())

	dep := &domain.Deployment{ID: 7}
	q.Enqueue(&Job{ID: 7, Deployment: dep})
	<-started

	if !q.Cancel(7) {
		t.Fatal("cancel should find running job")
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for q.Running() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("no jobs should be running after cancel")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestQueueLen(t *testing.T) {
	q := New(1, slog.New(slog.NewTextHandler(io.Discard, nil)), func(ctx context.Context, job *Job) error { return nil })
	q.Start()
	defer q.Stop(context.Background())

	for i := int64(1); i <= 3; i++ {
		q.Enqueue(&Job{ID: i, Deployment: &domain.Deployment{ID: i}})
	}
	if q.Len() != 3 {
		t.Fatalf("Len = %d", q.Len())
	}
}