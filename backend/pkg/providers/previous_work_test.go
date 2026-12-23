package providers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
)

type previousWorkDB struct {
	database.Querier

	findings []database.Finding
	calls    []database.Toolcall
	files    []string
	filesErr error
}

func (q *previousWorkDB) GetFlowFindings(ctx context.Context, _ int64) ([]database.Finding, error) {
	return q.findings, ctx.Err()
}

func (q *previousWorkDB) GetFlowLongestToolcalls(
	ctx context.Context, _ database.GetFlowLongestToolcallsParams,
) ([]database.Toolcall, error) {
	return q.calls, ctx.Err()
}

func (q *previousWorkDB) GetFlowWrittenFiles(ctx context.Context, _ database.GetFlowWrittenFilesParams) ([]string, error) {
	return q.files, errors.Join(q.filesErr, ctx.Err())
}

func TestPreviousWork_PreviousWork_ListsFindingsLongCallsAndFiles(t *testing.T) {
	fp := &flowProvider{flowID: 7, db: &previousWorkDB{
		findings: []database.Finding{{Severity: database.FindingSeverityHigh, Title: "SQL injection", Target: "10.0.0.5"}},
		calls: []database.Toolcall{{
			ID: 31, Name: "terminal", DurationSeconds: 412.4, Status: database.ToolcallStatusFinished,
			Args: []byte(`{"input":"nmap -p-\n10.0.0.5","message":"Scan."}`),
		}},
		files: []string{"/work/scan.txt"},
	}}

	assert.Equal(t, "Recorded findings:\n- [high] SQL injection @ 10.0.0.5\n"+
		"Tool calls that took long:\n- #31 terminal ran 412s, finished: nmap -p- 10.0.0.5\n"+
		"Files written:\n- /work/scan.txt", fp.previousWork(t.Context()))
}

func TestPreviousWork_PreviousWork_StaysBoundedAndKeepsWhatItCanRead(t *testing.T) {
	db := &previousWorkDB{filesErr: errors.New("connection reset")}
	for i := range 200 {
		db.findings = append(db.findings, database.Finding{Title: fmt.Sprintf("%d %s", i, strings.Repeat("é", 400))})
	}

	got := (&flowProvider{db: db}).previousWork(t.Context())

	assert.LessOrEqual(t, len(got), 8*1024)
	assert.Contains(t, got, "Recorded findings:\n- [] 0 ")
}

func TestPreviousWork_CompactTasks_KeepsFiftyTasksWithinTheBudget(t *testing.T) {
	var tasks []database.Task
	for range 50 {
		tasks = append(tasks, database.Task{Input: strings.Repeat("é", 4000), Result: strings.Repeat("r", 9000)})
	}

	compact := compactTasks(tasks)

	total := 0
	for _, task := range compact {
		total += len(task.Input) + len(task.Result)
		assert.True(t, strings.HasSuffix(task.Result, "… [shortened]"))
	}
	assert.Less(t, total, 26*1024)
	assert.Len(t, tasks[0].Result, 9000, "the stored tasks are not changed")
}

func TestPreviousWork_CompactTasks_LeavesShortTasksWhole(t *testing.T) {
	tasks := []database.Task{{Input: strings.Repeat("i", 2000), Result: strings.Repeat("r", 9000)}}

	assert.Equal(t, tasks, compactTasks(tasks))
}
