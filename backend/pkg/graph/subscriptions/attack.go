package subscriptions

import (
	"context"
	"sync"
	"time"

	"defendit/pkg/graph/model"
)

const attackSignalInterval = time.Second

// throttle runs an action for a key at most once an interval. A call inside the interval is
// remembered and run when it ends, so the last change is never lost.
type throttle struct {
	interval time.Duration
	run      func(key int64)

	mx      sync.Mutex
	last    map[int64]time.Time
	pending map[int64]bool
}

func newThrottle(interval time.Duration, run func(int64)) *throttle {
	return &throttle{interval: interval, run: run, last: map[int64]time.Time{}, pending: map[int64]bool{}}
}

func (t *throttle) signal(key int64) {
	t.mx.Lock()
	defer t.mx.Unlock()

	if t.pending[key] {
		return
	}
	wait := t.interval - time.Since(t.last[key])
	if wait <= 0 {
		t.last[key] = time.Now()
		go t.run(key)
		return
	}
	t.pending[key] = true
	time.AfterFunc(wait, func() {
		t.mx.Lock()
		delete(t.pending, key)
		t.last[key] = time.Now()
		t.mx.Unlock()
		t.run(key)
	})
}

func (s *controller) publishAttackChain(flowID int64) {
	s.attackChainChanged.Publish(context.Background(), flowID, &model.AttackChainSignal{
		FlowID: flowID, ChangedAt: time.Now().UTC(),
	})
}

func (p *flowPublisher) AttackChainChanged(context.Context) {
	p.ctrl.attackSignals.signal(p.flowID)
}

func (s *flowSubscriber) AttackChainChanged(ctx context.Context) (<-chan *model.AttackChainSignal, error) {
	return s.ctrl.attackChainChanged.Subscribe(ctx, s.flowID), nil
}
