package tools

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"testing"

	"defendit/pkg/config"
	"defendit/pkg/database"
	"defendit/pkg/report"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedFinding struct {
	finding           report.Finding
	source            database.FindingSource
	taskID, subtaskID *int64
}

type fakeFindingProvider struct {
	recorded  []recordedFinding
	reviewed  []reviewedFinding
	stored    database.Finding
	unchanged bool
	err       error
}

type reviewedFinding struct {
	id, subtaskID int64
	status        database.FindingStatus
	note          string
}

func (p *fakeFindingProvider) ReviewFinding(
	ctx context.Context, findingID, subtaskID int64, status database.FindingStatus, note string,
) (database.Finding, bool, error) {
	if err := ctx.Err(); err != nil {
		return database.Finding{}, false, err
	}
	p.reviewed = append(p.reviewed, reviewedFinding{findingID, subtaskID, status, note})
	return p.stored, !p.unchanged, p.err
}

func (p *fakeFindingProvider) RecordFinding(
	ctx context.Context, finding report.Finding, source database.FindingSource, taskID, subtaskID *int64,
) (database.Finding, error) {
	if err := ctx.Err(); err != nil {
		return database.Finding{}, err
	}
	p.recorded = append(p.recorded, recordedFinding{finding, source, taskID, subtaskID})
	return p.stored, p.err
}

func findingArgs(changes map[string]any) map[string]any {
	args := map[string]any{
		"title": "SQL injection", "target": "https://shop.example.com/search", "severity": "low",
		"cvss_vector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", "cwe": "CWE-89",
		"description": "Raw query.", "proof_of_concept": "```\ncurl\n```", "impact": "Full read.", "remediation": "Bind.",
		"message": "Recording it.",
	}
	maps.Copy(args, changes)
	return args
}

func TestFinding_Handle_RecordsWithTheRatingOfTheVector(t *testing.T) {
	task, subtask := int64(3), int64(4)
	provider := &fakeFindingProvider{stored: database.Finding{
		ID: 12, Severity: database.FindingSeverityCritical, CvssScore: sql.NullFloat64{Float64: 9.8, Valid: true},
	}}

	answer, err := NewFindingTool(1, &task, &subtask, provider).Handle(t.Context(), RecordFindingToolName, mustJSON(findingArgs(nil)))

	require.NoError(t, err)
	assert.Equal(t, "finding #12 recorded (critical, CVSS 9.8); continue with your work", answer)
	score := 9.8
	require.Len(t, provider.recorded, 1)
	assert.Equal(t, recordedFinding{
		finding: report.Finding{
			Title: "SQL injection", Target: "https://shop.example.com/search", Severity: "critical", Score: &score,
			Vector: "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H", CWE: "CWE-89",
			Description: "Raw query.", ProofOfConcept: "```\ncurl\n```", Impact: "Full read.", Remediation: "Bind.",
		},
		source: "agent", taskID: &task, subtaskID: &subtask,
	}, provider.recorded[0])
}

func TestFinding_Handle_TellsTheAgentThatTheUsersVersionStays(t *testing.T) {
	provider := &fakeFindingProvider{stored: database.Finding{ID: 5, Severity: database.FindingSeverityInfo, Edited: true}}

	answer, err := NewFindingTool(1, nil, nil, provider).Handle(t.Context(), RecordFindingToolName, mustJSON(findingArgs(nil)))

	require.NoError(t, err)
	assert.Equal(t, "finding #5 (info) was edited by the user, whose version stays; continue with your work", answer)
}

func TestFinding_Handle_NamesTheStoredIdsKnownToBeExploited(t *testing.T) {
	for name, tc := range map[string]struct {
		stored database.Finding
		want   string
	}{
		"an id used in ransomware attacks": {
			database.Finding{ID: 7, Severity: database.FindingSeverityHigh, Cve: "cve-2021-44228"},
			"finding #7 recorded (high); CVE-2021-44228 has been in CISA's catalog of known exploited vulnerabilities since 2021-12-10 and is used in ransomware attacks; continue with your work",
		},
		"an id without known use in ransomware attacks": {
			database.Finding{ID: 7, Severity: database.FindingSeverityHigh, Cve: "CVE-2014-6271"},
			"finding #7 recorded (high); CVE-2014-6271 has been in CISA's catalog of known exploited vulnerabilities since 2022-01-28; continue with your work",
		},
		"a finding the user edited": {
			database.Finding{ID: 7, Severity: database.FindingSeverityHigh, Cve: "CVE-2014-6271", Edited: true},
			"finding #7 (high) was edited by the user, whose version stays; CVE-2014-6271 has been in CISA's catalog of known exploited vulnerabilities since 2022-01-28; continue with your work",
		},
		"an id that is not listed": {
			database.Finding{ID: 7, Severity: database.FindingSeverityHigh, Cve: "CVE-1999-0001"},
			"finding #7 recorded (high); continue with your work",
		},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &fakeFindingProvider{stored: tc.stored}

			answer, err := NewFindingTool(1, nil, nil, provider).Handle(t.Context(), RecordFindingToolName, mustJSON(findingArgs(nil)))

			require.NoError(t, err)
			assert.Equal(t, tc.want, answer)
		})
	}
}

func TestFinding_Handle_AsksTheAgentToRepairWhatCannotBeRecorded(t *testing.T) {
	for name, tc := range map[string]struct {
		args map[string]any
		want string
	}{
		"blank fields":         {findingArgs(map[string]any{"target": " ", "impact": ""}), "fill in target, impact and call the tool again"},
		"an incomplete vector": {findingArgs(map[string]any{"cvss_vector": "CVSS:3.1/AV:N"}), "cvss_vector cannot be scored"},
		"a list for a text":    {findingArgs(map[string]any{"title": []string{"a"}}), "arguments are malformed"},
	} {
		t.Run(name, func(t *testing.T) {
			provider := &fakeFindingProvider{}
			answer, err := NewFindingTool(1, nil, nil, provider).Handle(t.Context(), RecordFindingToolName, mustJSON(tc.args))
			require.NoError(t, err, "an error would run the same call again")
			assert.Contains(t, answer, "the finding was not recorded")
			assert.Contains(t, answer, tc.want)
			assert.Empty(t, provider.recorded)
		})
	}
}

func TestFinding_Handle_ReturnsAStorageFailureAsAnError(t *testing.T) {
	lost := errors.New("connection lost")

	_, err := NewFindingTool(1, nil, nil, &fakeFindingProvider{err: lost}).Handle(t.Context(), RecordFindingToolName, mustJSON(findingArgs(nil)))

	require.ErrorIs(t, err, lost)
}

func TestFinding_NewFindingTool_IsOfferedToTheAgentsThatVerifyWeaknesses(t *testing.T) {
	handler := ExecutorHandler(func(context.Context, string, json.RawMessage) (string, error) { return "", nil })

	for name, build := range map[string]func(FlowToolsExecutor) (ContextToolsExecutor, error){
		"the pentester": func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetPentesterExecutor(PentesterExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, HackResult: handler,
			})
		},
		"the primary agent": func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetPrimaryExecutor(PrimaryExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, Pentester: handler, Barrier: handler,
			})
		},
		"the assistant": func(e FlowToolsExecutor) (ContextToolsExecutor, error) {
			return e.GetAssistantExecutor(AssistantExecutorConfig{
				Adviser: handler, Coder: handler, Installer: handler, Memorist: handler, Searcher: handler, Pentester: handler, UseAgents: true,
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, provided := range []bool{true, false} {
				db := &fakeContainerDB{row: toolsSandboxRow(database.ContainerStatusRunning, "primary")}
				executor, err := NewFlowToolsExecutor(db, &config.Config{}, &fakeDockerClient{}, nil, 1, 1)
				require.NoError(t, err)
				if provided {
					executor.SetFindingProvider(&fakeFindingProvider{})
				}
				built, err := build(executor)
				require.NoError(t, err)

				var offered []string
				for _, tool := range built.Tools() {
					offered = append(offered, tool.Function.Name)
				}
				assert.Equal(t, provided, built.IsFunctionExists("record_finding"))
				if provided {
					assert.Contains(t, offered, "record_finding")
				} else {
					assert.NotContains(t, offered, "record_finding")
				}
			}
		})
	}
}
