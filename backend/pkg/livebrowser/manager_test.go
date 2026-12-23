package livebrowser

import (
	"context"
	"database/sql"
	"net"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type flowTable struct {
	database.Querier
	flows map[int64]database.FlowStatus
}

func (f flowTable) GetFlow(ctx context.Context, id int64) (database.Flow, error) {
	if ctx.Err() != nil {
		return database.Flow{}, ctx.Err()
	}
	status, ok := f.flows[id]
	if !ok {
		return database.Flow{}, sql.ErrNoRows
	}
	return database.Flow{ID: id, Status: status}, nil
}

func TestManager_State_SaysWhyThereIsNoSession(t *testing.T) {
	t.Parallel()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, closed.Close())

	flows := flowTable{flows: map[int64]database.FlowStatus{
		1: database.FlowStatusRunning, 2: database.FlowStatusFinished, 3: database.FlowStatusFailed,
	}}
	manager := func(cfg config.Config) *Manager {
		m := NewManager(&cfg, flows, nil, nil)
		t.Cleanup(m.Shutdown)
		return m
	}
	up := config.Config{LiveBrowserEnabled: true, LiveBrowserURL: "http://" + listener.Addr().String()}

	for _, tc := range []struct {
		name string
		cfg  config.Config
		flow int64
		want Status
	}{
		{name: "switched off", cfg: config.Config{LiveBrowserURL: up.LiveBrowserURL}, flow: 1, want: StatusDisabled},
		{name: "no address", cfg: config.Config{LiveBrowserEnabled: true}, flow: 1, want: StatusDisabled},
		{
			name: "a scope that cannot be read",
			cfg:  config.Config{LiveBrowserEnabled: true, LiveBrowserURL: up.LiveBrowserURL, LiveBrowserScope: "a b"},
			flow: 1, want: StatusDisabled,
		},
		{
			name: "nothing listens",
			cfg:  config.Config{LiveBrowserEnabled: true, LiveBrowserURL: "http://" + closed.Addr().String()},
			flow: 1, want: StatusUnreachable,
		},
		{name: "a running flow", cfg: up, flow: 1, want: StatusNone},
		{name: "a finished flow", cfg: up, flow: 2, want: StatusFinished},
		{name: "a failed flow", cfg: up, flow: 3, want: StatusFinished},
		{name: "a deleted flow", cfg: up, flow: 4, want: StatusFinished},
	} {
		assert.Equal(t, tc.want, manager(tc.cfg).State(t.Context(), tc.flow).Status, tc.name)
	}
}

func TestManager_Start_RefusesBeforeItConnects(t *testing.T) {
	t.Parallel()

	m := NewManager(&config.Config{LiveBrowserEnabled: true, LiveBrowserURL: "http://127.0.0.1:1", LiveBrowserMaxSessions: 1},
		flowTable{flows: map[int64]database.FlowStatus{
			1: database.FlowStatusRunning, 2: database.FlowStatusRunning, 3: database.FlowStatusFinished,
		}}, nil, nil)
	t.Cleanup(m.Shutdown)

	_, err := m.Start(t.Context(), 3)
	assert.ErrorIs(t, err, ErrFlowClosed)
	_, err = m.Start(t.Context(), 1)
	assert.ErrorIs(t, err, ErrUnreachable)

	m.sessions[1] = &Session{flowID: 1}
	_, err = m.Start(t.Context(), 2)
	assert.ErrorContains(t, err, "all 1 browser sessions are in use")
	delete(m.sessions, 1)

	var none *Manager
	assert.False(t, none.Enabled())
	none.Close(1, ReasonClosed)
	none.Shutdown()
	_, err = none.Start(t.Context(), 1)
	assert.ErrorIs(t, err, ErrDisabled)
}
