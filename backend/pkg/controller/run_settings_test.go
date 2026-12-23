package controller

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"defendit/pkg/config"
	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newBoundedTask(db *runRowsDB, provider *agentFakeProvider, cfg config.Config) *taskWorker {
	tw := newTaskOfRealSubtasks(db, provider, &noopFlowWorker{flowID: 7})
	tw.taskCtx.Config = &cfg

	return tw
}

func seconds(n int32) sql.NullInt32 { return sql.NullInt32{Int32: n, Valid: true} }

func TestRunSettings_BoundPlan_DropsTheStepsPastTheSubtaskLimit(t *testing.T) {
	db := newRunRowsDB(31, 32, 33)
	db.settings.SubtasksPerTask = sql.NullInt32{Int32: 1, Valid: true}
	provider := &agentFakeProvider{}
	tw := newBoundedTask(db, provider, config.Config{})

	require.NoError(t, tw.Run(t.Context()))

	assert.Equal(t, []int64{31}, provider.performed)
	assert.Equal(t, map[int64]database.SubtaskStatus{31: database.SubtaskStatusFinished}, db.snapshot().subtasks)
	assert.Contains(t, db.messages, "2 planned subtasks were dropped because the task has run as many "+
		"subtasks as it may (1). The report is written from what has been done so far.")
	assert.Equal(t, []string{"report"}, db.recordedReports())
	assert.Equal(t, database.TaskStatusFinished, db.snapshot().task)
}

func TestRunSettings_BoundPlan_EndsATaskOutOfTimeWithoutRefining(t *testing.T) {
	db := newRunRowsDB(31, 32)
	db.settings.TimeBudgetSeconds = seconds(100)
	provider := &agentFakeProvider{
		onRefine: func() error { return errors.New("the refiner ran after the time was used up") },
	}
	provider.onPerform = func() {
		db.mx.Lock()
		defer db.mx.Unlock()
		db.worked = 100
	}
	tw := newBoundedTask(db, provider, config.Config{})

	require.NoError(t, tw.Run(t.Context()))

	assert.Equal(t, []int64{31}, provider.performed, "the step under way when the time ran out is finished")
	assert.Contains(t, db.messages, "1 planned subtask was dropped because the time budget of 1 minute is "+
		"used up. The report is written from what has been done so far.")
	assert.Equal(t, []string{"report"}, db.recordedReports())
	assert.Equal(t, database.TaskStatusFinished, db.snapshot().task)
}

func TestRunSettings_BoundPlan_KeepsThePlanWhileThereIsTime(t *testing.T) {
	db := newRunRowsDB(31, 32)
	provider := &agentFakeProvider{}
	tw := newBoundedTask(db, provider, config.Config{AgentTimeBudgetSeconds: 3600})

	require.NoError(t, tw.Run(t.Context()))

	assert.Equal(t, []int64{31, 32}, provider.performed)
	assert.Zero(t, db.count("DeleteSubtasks"))
}

func TestRunSettings_TaskClock_AddsOnlyTheTimeOfARun(t *testing.T) {
	db := newRunRowsDB(31)
	provider := &agentFakeProvider{onPerform: func() { time.Sleep(300 * time.Millisecond) }}
	tw := newBoundedTask(db, provider, config.Config{})

	// Time that passes before the run is not work of the task.
	time.Sleep(2 * time.Second)
	require.NoError(t, tw.Run(context.Background()))

	assert.GreaterOrEqual(t, db.worked, 0.3)
	assert.Less(t, db.worked, 1.8)
}
