package graph

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
	"unicode/utf8"

	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"
	"defendit/pkg/report"

	"github.com/lib/pq"
)

// MUST stay in sync with the frontend forms (features/reports).
const (
	maxFindingLineLen       = 1000
	maxFindingTextLen       = 100_000
	maxReportLineLen        = 300
	maxReportInstructionLen = 4000
	maxBrandingLineLen      = 200
	maxLogoBytes            = 512 << 10
	maxLogoPixels           = 4096
)

type limitedField struct {
	name, value string
	limit       int
}

func validateFieldLengths(fields ...limitedField) error {
	for _, field := range fields {
		if utf8.RuneCountInString(field.value) > field.limit {
			return fmt.Errorf("%s must not exceed %d characters", field.name, field.limit)
		}
	}
	return nil
}

func findingUpdate(flowID, findingID int64, input model.UpdateFindingInput) (database.UpdateFindingParams, error) {
	params := database.UpdateFindingParams{
		Title:          report.OneLine(input.Title),
		Status:         database.FindingStatus(input.Status),
		Cve:            report.OneLine(input.Cve),
		Cwe:            report.OneLine(input.Cwe),
		Target:         report.OneLine(input.Target),
		Description:    input.Description,
		ProofOfConcept: input.ProofOfConcept,
		Impact:         input.Impact,
		Remediation:    input.Remediation,
		ID:             findingID,
		FlowID:         flowID,
	}
	if params.Title == "" {
		return params, errors.New("title is required")
	}
	if err := validateFieldLengths(
		limitedField{"title", params.Title, maxFindingLineLen},
		limitedField{"target", params.Target, maxFindingLineLen},
		limitedField{"cve", params.Cve, maxFindingLineLen},
		limitedField{"cwe", params.Cwe, maxFindingLineLen},
		limitedField{"description", params.Description, maxFindingTextLen},
		limitedField{"proof of concept", params.ProofOfConcept, maxFindingTextLen},
		limitedField{"impact", params.Impact, maxFindingTextLen},
		limitedField{"remediation", params.Remediation, maxFindingTextLen},
	); err != nil {
		return params, err
	}

	if vector := strings.TrimSpace(input.CvssVector); vector != "" {
		if _, err := report.ScoreCVSS(vector); err != nil {
			return params, fmt.Errorf("the CVSS vector cannot be scored: %w", err)
		}
	}
	severity, score, vector := report.Rate(string(input.Severity), input.CvssVector)
	params.Severity, params.CvssVector = database.FindingSeverity(severity), vector
	if score != nil {
		params.CvssScore = sql.NullFloat64{Float64: *score, Valid: true}
	}
	return params, nil
}

func findingError(action string, err error) error {
	var stored *pq.Error
	if errors.As(err, &stored) && stored.Code.Name() == "unique_violation" {
		return errors.New("another finding of this flow already has this title and target")
	}
	return fmt.Errorf("failed to %s the finding: %w", action, err)
}

func reportRequest(input model.CreateFlowReportInput) (controller.ReportRequest, error) {
	request := controller.ReportRequest{
		Template:        report.Template(input.Template),
		ExtractFindings: input.ExtractFindings,
	}
	for _, field := range []struct {
		target *string
		value  *string
	}{{&request.Title, input.Title}, {&request.Client, input.Client}, {&request.Language, input.Language}} {
		if field.value != nil {
			*field.target = *field.value
		}
	}
	return request, validateFieldLengths(
		limitedField{"title", request.Title, maxReportLineLen},
		limitedField{"client", request.Client, maxReportLineLen},
		limitedField{"language", request.Language, maxBrandingLineLen},
	)
}

func brandingUpdate(uid int64, input model.UpdateReportBrandingInput) (database.SaveReportBrandingParams, error) {
	params := database.SaveReportBrandingParams{
		UserID:  uid,
		Company: report.OneLine(input.Company),
		Accent:  strings.TrimSpace(input.Accent),
		Footer:  report.OneLine(input.Footer),
	}
	if err := validateFieldLengths(
		limitedField{"company", params.Company, maxBrandingLineLen},
		limitedField{"footer", params.Footer, maxBrandingLineLen},
	); err != nil {
		return params, err
	}
	if params.Accent != "" && !report.ValidAccent(params.Accent) {
		return params, errors.New("the accent colour must look like #CE1126")
	}
	if input.Logo == nil || *input.Logo == "" {
		return params, nil
	}

	logo, err := decodeLogo(*input.Logo)
	params.Logo = logo
	return params, err
}

func decodeLogo(url string) ([]byte, error) {
	if len(url) > base64.StdEncoding.EncodedLen(maxLogoBytes)+64 {
		return nil, fmt.Errorf("the logo must not exceed %d KB", maxLogoBytes>>10)
	}
	_, encoded, found := strings.Cut(url, ";base64,")
	if !found {
		return nil, errors.New("the logo must be a base64 data URL")
	}
	logo, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("the logo is not valid base64: %w", err)
	}
	if len(logo) > maxLogoBytes {
		return nil, fmt.Errorf("the logo must not exceed %d KB", maxLogoBytes>>10)
	}
	size, _, err := image.DecodeConfig(bytes.NewReader(logo))
	if err != nil {
		return nil, errors.New("the logo must be a PNG or JPEG image")
	}
	if size.Width > maxLogoPixels || size.Height > maxLogoPixels {
		return nil, fmt.Errorf("the logo must not exceed %d pixels on a side", maxLogoPixels)
	}
	return logo, nil
}
