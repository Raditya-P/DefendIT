package subscriptions

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttack_AttackChainChanged_SignalsAtMostOnceASecondAndNeverLosesTheLastChange(t *testing.T) {
	ctrl := NewSubscriptionsController()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events, err := ctrl.NewFlowSubscriber(1, 5).AttackChainChanged(ctx)
	require.NoError(t, err)
	other, err := ctrl.NewFlowSubscriber(1, 6).AttackChainChanged(ctx)
	require.NoError(t, err)
	publisher := ctrl.NewFlowPublisher(1, 5)
	next := func() time.Time {
		t.Helper()
		select {
		case signal := <-events:
			assert.Equal(t, int64(5), signal.FlowID)
			return time.Now()
		case <-time.After(10 * time.Second):
			t.Fatal("no signal arrived")
			return time.Time{}
		}
	}

	started := time.Now()
	publisher.AttackChainChanged(ctx)
	next()
	for range 20 {
		publisher.AttackChainChanged(ctx)
	}
	assert.GreaterOrEqual(t, next().Sub(started), 900*time.Millisecond)

	select {
	case <-events:
		t.Fatal("twenty changes within one interval gave more than one signal")
	case <-other:
		t.Fatal("another flow was told")
	case <-time.After(1500 * time.Millisecond):
	}
}
