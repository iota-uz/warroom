package main

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
)

// parallelRunner manages concurrent scenario execution with cost limits.
// Used by Runner, SingleModelRunner, and VotingRunner.
type parallelRunner struct {
	parallelism int
	maxCost     float64

	mu          sync.Mutex
	totalCost   float64
	costAborted atomic.Bool
}

// run executes fn(ctx, i) for i in [0, n) with bounded parallelism,
// context cancellation, and cost abort checks.
func (p *parallelRunner) run(ctx context.Context, n int, fn func(ctx context.Context, i int)) {
	sem := make(chan struct{}, p.parallelism)
	var wg sync.WaitGroup

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			if ctx.Err() != nil || p.costAborted.Load() {
				return
			}

			sem <- struct{}{}
			defer func() { <-sem }()

			if ctx.Err() != nil || p.costAborted.Load() {
				return
			}

			fn(ctx, idx)
		}(i)
	}

	wg.Wait()
}

// addCost accumulates cost and triggers abort if max is exceeded.
func (p *parallelRunner) addCost(cost float64) {
	if p.maxCost <= 0 {
		return
	}
	p.mu.Lock()
	p.totalCost += cost
	over := p.totalCost > p.maxCost
	p.mu.Unlock()
	if over {
		p.costAborted.Store(true)
		log.Printf("Max cost $%.2f exceeded (total $%.4f). Aborting remaining scenarios.", p.maxCost, p.totalCost)
	}
}
