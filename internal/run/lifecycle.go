package run

import (
	"context"
	"fmt"
	"sync"
)

type Step interface {
	Name() string
	Start(context.Context) error
	Stop(context.Context) error
}

type Lifecycle struct {
	steps []Step
	mu    sync.Mutex
	run   []Step
}

func New(steps ...Step) *Lifecycle { return &Lifecycle{steps: steps} }

func (l *Lifecycle) Start(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, step := range l.steps {
		if err := step.Start(ctx); err != nil {
			for i := len(l.run) - 1; i >= 0; i-- {
				_ = l.run[i].Stop(ctx)
			}
			l.run = nil
			return fmt.Errorf("start %s: %w", step.Name(), err)
		}
		l.run = append(l.run, step)
	}
	return nil
}

func (l *Lifecycle) Stop(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var first error
	for i := len(l.run) - 1; i >= 0; i-- {
		if err := l.run[i].Stop(ctx); err != nil && first == nil {
			first = fmt.Errorf("stop %s: %w", l.run[i].Name(), err)
		}
	}
	l.run = nil
	return first
}
