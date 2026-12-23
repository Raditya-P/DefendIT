package controller

import (
	"context"
	"fmt"
	"sync"
	"time"

	"defendit/pkg/database"
	"defendit/pkg/runsettings"

	"github.com/sirupsen/logrus"
)

// taskClockInterval bounds how much of the work time of a task a crash can lose, and how far the
// time an agent is told about lags behind.
const taskClockInterval = 5 * time.Second

// FlowOption sets something about a flow that is about to be created.
type FlowOption func(*newFlowWorkerCtx)

// WithRunSettings stores what the owner sets for a new flow. It has no effect on an existing one.
func WithRunSettings(overrides runsettings.Overrides) FlowOption {
	return func(fwc *newFlowWorkerCtx) { fwc.runSettings = overrides }
}

// runSettings is read each time, so that a change by the owner counts from the next step.
func (fc *FlowContext) runSettings(ctx context.Context) runsettings.Settings {
	if fc.Config == nil {
		return runsettings.Installation(nil)
	}
	settings, err := runsettings.ForFlow(ctx, fc.DB, fc.Config, fc.FlowID)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).Warn("using the run settings of the installation")
	}
	return settings
}

// taskClock adds the time the agents work on a task to the task. It runs only while a run of the
// task does, so the time the task waits for the user does not count.
type taskClock struct {
	db     database.Querier
	taskID int64

	mx      sync.Mutex
	counted time.Time

	stopping chan struct{}
	stopped  chan struct{}
}

// startTaskClock returns nil without a configuration; the methods of a nil clock do nothing.
func (fc *FlowContext) startTaskClock(taskID int64) *taskClock {
	if fc.Config == nil {
		return nil
	}
	c := &taskClock{
		db: fc.DB, taskID: taskID, counted: time.Now(),
		stopping: make(chan struct{}), stopped: make(chan struct{}),
	}
	go func() {
		defer close(c.stopped)
		ticker := time.NewTicker(taskClockInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				c.flush()
			case <-c.stopping:
				return
			}
		}
	}()
	return c
}

// flush writes on a context of its own: the time of a stopped run has been spent too.
func (c *taskClock) flush() {
	if c == nil {
		return
	}
	c.mx.Lock()
	defer c.mx.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), statusWriteTimeout)
	defer cancel()

	now := time.Now()
	err := c.db.AddTaskWorkSeconds(ctx, database.AddTaskWorkSecondsParams{
		Seconds: now.Sub(c.counted).Seconds(),
		ID:      c.taskID,
	})
	if err != nil {
		logrus.WithError(err).WithField("task_id", c.taskID).Warn("failed to record the work time of a task")
		return
	}
	c.counted = now
}

func (c *taskClock) stop() {
	if c == nil {
		return
	}
	close(c.stopping)
	<-c.stopped
	c.flush()
}

func (tw *taskWorker) timeSpent(ctx context.Context, settings runsettings.Settings) (bool, error) {
	if settings.TimeBudgetSeconds <= 0 {
		return false, nil
	}
	task, err := tw.taskCtx.DB.GetTask(ctx, tw.taskCtx.TaskID)
	if err != nil {
		return false, fmt.Errorf("failed to get task %d: %w", tw.taskCtx.TaskID, err)
	}
	return runsettings.BudgetLevel(task.WorkSeconds, settings.TimeBudgetSeconds) >= runsettings.BudgetSpent, nil
}

// boundPlan drops the subtasks that have not started once the task has used its time or has run as
// many subtasks as it may, and tells the user why. A subtask that is under way goes on.
func (tw *taskWorker) boundPlan(ctx context.Context) error {
	settings := tw.taskCtx.runSettings(ctx)
	subtasks, err := tw.taskCtx.DB.GetTaskSubtasks(ctx, tw.taskCtx.TaskID)
	if err != nil {
		return fmt.Errorf("failed to get task %d subtasks: %w", tw.taskCtx.TaskID, err)
	}

	var planned []int64
	completed := 0
	for _, subtask := range subtasks {
		switch subtask.Status {
		case database.SubtaskStatusCreated:
			planned = append(planned, subtask.ID)
		case database.SubtaskStatusFinished, database.SubtaskStatusFailed:
			completed++
		}
	}
	if len(planned) == 0 {
		return nil
	}

	spent, err := tw.timeSpent(ctx, settings)
	if err != nil {
		return err
	}
	var reason string
	switch {
	case spent:
		reason = fmt.Sprintf("the time budget of %s is used up",
			runsettings.FormatDuration(settings.TimeBudgetSeconds))
	case completed >= settings.SubtasksPerTask:
		reason = fmt.Sprintf("the task has run as many subtasks as it may (%d)", settings.SubtasksPerTask)
	default:
		return nil
	}

	if err := tw.taskCtx.DB.DeleteSubtasks(ctx, planned); err != nil {
		return fmt.Errorf("failed to drop the planned subtasks of task %d: %w", tw.taskCtx.TaskID, err)
	}
	tw.stc.InvalidateSubtasks(planned)

	message := fmt.Sprintf("%d planned subtasks were dropped because %s. The report is written from what has "+
		"been done so far.", len(planned), reason)
	if len(planned) == 1 {
		message = fmt.Sprintf("1 planned subtask was dropped because %s. The report is written from what has "+
			"been done so far.", reason)
	}
	if _, err := tw.taskCtx.MsgLog.PutTaskMsg(
		ctx, database.MsglogTypeAnswer, tw.taskCtx.TaskID, "", message,
	); err != nil {
		return fmt.Errorf("failed to tell why subtasks of task %d were dropped: %w", tw.taskCtx.TaskID, err)
	}

	task, err := tw.taskCtx.DB.GetTask(ctx, tw.taskCtx.TaskID)
	if err != nil {
		return fmt.Errorf("failed to get task %d: %w", tw.taskCtx.TaskID, err)
	}
	remaining, err := tw.taskCtx.DB.GetTaskSubtasks(ctx, tw.taskCtx.TaskID)
	if err != nil {
		return fmt.Errorf("failed to get task %d subtasks: %w", tw.taskCtx.TaskID, err)
	}
	tw.taskCtx.Publisher.TaskUpdated(ctx, task, remaining)

	return nil
}
