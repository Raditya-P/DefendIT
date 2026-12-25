package controller

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"defendit/pkg/database"
	"defendit/pkg/graph/subscriptions"
	"defendit/pkg/kev"
	"defendit/pkg/report"
	"defendit/pkg/tools"

	"github.com/sirupsen/logrus"
)

type findingRecorder struct {
	db     database.Querier
	flowID int64
	pub    subscriptions.FlowPublisher
	chain  *AttackRecorder
}

func NewFindingRecorder(db database.Querier, flowID int64, pub subscriptions.FlowPublisher) tools.FindingProvider {
	return &findingRecorder{db: db, flowID: flowID, pub: pub, chain: NewAttackRecorder(db, flowID, pub)}
}

func (r *findingRecorder) RecordFinding(
	ctx context.Context,
	finding report.Finding,
	source database.FindingSource,
	taskID, subtaskID *int64,
) (database.Finding, error) {
	params := database.RecordFindingParams{
		Title:          database.SanitizeUTF8(report.OneLine(finding.Title)),
		Severity:       database.FindingSeverity(finding.Severity),
		Source:         source,
		CvssVector:     finding.Vector,
		Cve:            database.SanitizeUTF8(report.OneLine(finding.CVE)),
		Cwe:            database.SanitizeUTF8(report.OneLine(finding.CWE)),
		Target:         database.SanitizeUTF8(report.OneLine(finding.Target)),
		Description:    database.SanitizeUTF8(finding.Description),
		ProofOfConcept: database.SanitizeUTF8(finding.ProofOfConcept),
		Impact:         database.SanitizeUTF8(finding.Impact),
		Remediation:    database.SanitizeUTF8(finding.Remediation),
		FlowID:         r.flowID,
		TaskID:         database.Int64ToNullInt64(taskID),
		SubtaskID:      database.Int64ToNullInt64(subtaskID),
	}
	if finding.Score != nil {
		params.CvssScore = sql.NullFloat64{Float64: *finding.Score, Valid: true}
	}

	stored, err := r.db.RecordFinding(ctx, params)
	if err != nil {
		return database.Finding{}, fmt.Errorf("failed to store the finding: %w", err)
	}

	// Both timestamps of a new row come from its transaction; the update trigger moves the second.
	if stored.CreatedAt.Time.Equal(stored.UpdatedAt.Time) {
		r.pub.FindingAdded(ctx, stored)
	} else {
		r.pub.FindingUpdated(ctx, stored)
	}
	// The finding is stored whatever becomes of its picture in the attack chain.
	if err := r.chain.SyncFinding(ctx, stored); err != nil {
		logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{
			"flow_id": r.flowID, "finding_id": stored.ID,
		}).Warn("failed to add a finding to the attack chain")
	}

	return stored, nil
}

func (r *findingRecorder) ReviewFinding(
	ctx context.Context,
	findingID, subtaskID int64,
	status database.FindingStatus,
	note string,
) (database.Finding, bool, error) {
	stored, err := r.db.ReviewFinding(ctx, database.ReviewFindingParams{
		Status:    status,
		Note:      database.SanitizeUTF8(note),
		ID:        findingID,
		FlowID:    r.flowID,
		SubtaskID: subtaskID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		current, err := r.db.GetFlowFinding(ctx, database.GetFlowFindingParams{ID: findingID, FlowID: r.flowID})
		if errors.Is(err, sql.ErrNoRows) || (err == nil && current.SubtaskID != (sql.NullInt64{Int64: subtaskID, Valid: true})) {
			return database.Finding{}, false, tools.ErrNotOfSubtask
		}
		if err != nil {
			return database.Finding{}, false, fmt.Errorf("failed to get the finding: %w", err)
		}
		return current, false, nil
	}
	if err != nil {
		return database.Finding{}, false, fmt.Errorf("failed to store the verdict: %w", err)
	}

	r.pub.FindingUpdated(ctx, stored)
	if err := r.chain.SyncFinding(ctx, stored); err != nil {
		logrus.WithContext(ctx).WithError(err).WithFields(logrus.Fields{
			"flow_id": r.flowID, "finding_id": stored.ID,
		}).Warn("failed to bring the attack chain up to date with a reviewed finding")
	}

	return stored, true, nil
}

// ReportFinding is the form of a stored finding that reports are made of.
func ReportFinding(finding database.Finding) report.Finding {
	converted := report.Finding{
		ID:             finding.ID,
		Title:          finding.Title,
		Severity:       report.Severity(finding.Severity),
		Vector:         finding.CvssVector,
		CVE:            finding.Cve,
		CWE:            finding.Cwe,
		Target:         finding.Target,
		Description:    finding.Description,
		ProofOfConcept: finding.ProofOfConcept,
		Impact:         finding.Impact,
		Remediation:    finding.Remediation,
		Status:         string(finding.Status),
		KnownExploited: kev.Lookup(finding.Cve),
	}
	if finding.CvssScore.Valid {
		converted.Score = &finding.CvssScore.Float64
	}
	return converted
}
