package controller

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	obs "defendit/pkg/observability"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedSaves struct {
	mx    sync.Mutex
	saves []string
}

func (r *recordedSaves) SaveLater(_ int64, _, subtaskID *int64) {
	r.mx.Lock()
	defer r.mx.Unlock()
	if subtaskID == nil {
		r.saves = append(r.saves, "waiting")
		return
	}
	r.saves = append(r.saves, fmt.Sprintf("subtask %d", *subtaskID))
}

func (r *recordedSaves) list() []string {
	r.mx.Lock()
	defer r.mx.Unlock()
	return append([]string(nil), r.saves...)
}

func TestArtifacts_SaveFiles_RunsAfterEachSubtaskAndWhenTheFlowWaits(t *testing.T) {
	obs.InitObserver(context.Background(), nil, nil, nil)

	db := newRunRowsDB(31, 32)
	tasks := &scriptedTasks{}
	fw := newBareFlowWorker(db, tasks)
	saves := &recordedSaves{}
	fw.flowCtx.Files = saves
	tw := newTaskOfRealSubtasks(db, &agentFakeProvider{}, fw)
	tw.taskCtx.Files = saves
	tw.waiting = true
	tasks.tasks = []TaskWorker{tw}
	startFlowWorker(t, fw)

	require.NoError(t, fw.PutInput(context.Background(), "scan the host", nil, nil))
	require.Eventually(t, tw.IsCompleted, 5*time.Second, time.Millisecond)

	require.Eventually(t, func() bool {
		list := saves.list()
		return len(list) > 0 && list[len(list)-1] == "waiting"
	}, 5*time.Second, time.Millisecond)
	assert.Equal(t, []string{"subtask 31", "subtask 32", "waiting"}, saves.list())
}
