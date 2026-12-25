package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"defendit/pkg/database"
	"defendit/pkg/kev"
	"defendit/pkg/report"

	"github.com/sirupsen/logrus"
)

type RecordFindingAction struct {
	Title          string `json:"title" jsonschema:"required" jsonschema_description:"Short name of the weakness without the target, e.g. 'SQL injection in the search form'."`
	Target         string `json:"target" jsonschema:"required" jsonschema_description:"The one affected asset exactly as you tested it: URL, host:port, IP address or component. Never a placeholder."`
	Severity       string `json:"severity" jsonschema:"required,type=string,enum=critical,enum=high,enum=medium,enum=low,enum=info" jsonschema_description:"Your rating. The score of cvss_vector replaces it when a vector is given."`
	CVSSVector     string `json:"cvss_vector,omitempty" jsonschema_description:"CVSS 3.1 base vector with all eight metrics, e.g. 'CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H'. The score is computed from it. Leave it empty for an observation that has no impact of its own."`
	CVE            string `json:"cve,omitempty" jsonschema_description:"CVE identifier, only when you confirmed that this exact vulnerability applies."`
	CWE            string `json:"cwe,omitempty" jsonschema_description:"CWE identifier, e.g. 'CWE-89'."`
	Description    string `json:"description" jsonschema:"required" jsonschema_description:"What is wrong and why, in Markdown."`
	ProofOfConcept string `json:"proof_of_concept" jsonschema:"required" jsonschema_description:"The exact commands or requests that show the weakness and the relevant part of their real output, copied verbatim, in fenced Markdown code blocks."`
	Impact         string `json:"impact" jsonschema:"required" jsonschema_description:"What an attacker gains, in Markdown."`
	Remediation    string `json:"remediation" jsonschema:"required" jsonschema_description:"Specific steps that fix it, in Markdown."`
	Message        string `json:"message" jsonschema:"required,title=Finding message" jsonschema_description:"Engagement-log entry — a 1-2 short sentence running commentary naming the weakness you are recording. Written in the engagement language declared by your system prompt."`
}

type finding struct {
	flowID    int64
	taskID    *int64
	subtaskID *int64
	fp        FindingProvider
}

func NewFindingTool(flowID int64, taskID, subtaskID *int64, fp FindingProvider) Tool {
	return &finding{flowID: flowID, taskID: taskID, subtaskID: subtaskID, fp: fp}
}

func (f *finding) IsAvailable() bool { return f.fp != nil }

func (f *finding) Handle(ctx context.Context, name string, args json.RawMessage) (string, error) {
	if !f.IsAvailable() {
		return "", fmt.Errorf("findings are not available")
	}

	var action RecordFindingAction
	if err := json.Unmarshal(args, &action); err != nil {
		return fmt.Sprintf("the finding was not recorded, its arguments are malformed: %v: fix them and call the tool again", err), nil
	}
	if missing := action.missing(); len(missing) > 0 {
		return fmt.Sprintf("the finding was not recorded, fill in %s and call the tool again", strings.Join(missing, ", ")), nil
	}
	if vector := strings.TrimSpace(action.CVSSVector); vector != "" {
		if _, err := report.ScoreCVSS(vector); err != nil {
			return fmt.Sprintf("the finding was not recorded, its cvss_vector cannot be scored: %v: "+
				"send a complete CVSS 3.1 base vector or leave the field empty", err), nil
		}
	}

	severity, score, vector := report.Rate(action.Severity, action.CVSSVector)
	stored, err := f.fp.RecordFinding(ctx, report.Finding{
		Title:          action.Title,
		Severity:       severity,
		Score:          score,
		Vector:         vector,
		CVE:            action.CVE,
		CWE:            action.CWE,
		Target:         action.Target,
		Description:    action.Description,
		ProofOfConcept: action.ProofOfConcept,
		Impact:         action.Impact,
		Remediation:    action.Remediation,
	}, database.FindingSourceAgent, f.taskID, f.subtaskID)
	if err != nil {
		logrus.WithContext(ctx).WithError(err).WithFields(enrichLogrusFields(f.flowID, f.taskID, f.subtaskID, logrus.Fields{
			"tool": name,
		})).Error("failed to record a finding")
		return "", fmt.Errorf("failed to record the finding: %w", err)
	}

	rating := string(stored.Severity)
	if stored.CvssScore.Valid {
		rating = fmt.Sprintf("%s, CVSS %.1f", rating, stored.CvssScore.Float64)
	}
	exploited := exploitedNote(stored.Cve)
	if stored.Edited {
		return fmt.Sprintf("finding #%d (%s) was edited by the user, whose version stays%s; continue with your work", stored.ID, rating, exploited), nil
	}
	return fmt.Sprintf("finding #%d recorded (%s)%s; continue with your work", stored.ID, rating, exploited), nil
}

func exploitedNote(cve string) string {
	var note strings.Builder
	for _, entry := range kev.Lookup(cve) {
		fmt.Fprintf(&note, "; %s has been in CISA's catalog of known exploited vulnerabilities since %s", entry.CVE, entry.Added)
		if entry.Ransomware {
			note.WriteString(" and is used in ransomware attacks")
		}
	}
	return note.String()
}

func (a RecordFindingAction) missing() []string {
	var missing []string
	for _, field := range []struct{ name, value string }{
		{"title", a.Title}, {"target", a.Target}, {"description", a.Description},
		{"proof_of_concept", a.ProofOfConcept}, {"impact", a.Impact}, {"remediation", a.Remediation},
	} {
		if strings.TrimSpace(field.value) == "" {
			missing = append(missing, field.name)
		}
	}
	return missing
}
