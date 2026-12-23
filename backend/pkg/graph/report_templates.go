package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"defendit/pkg/controller"
	"defendit/pkg/database"
	"defendit/pkg/graph/model"
	"defendit/pkg/report"

	"github.com/lib/pq"
)

const maxReportTemplates = 100

// shippedTemplates are listed under negative IDs, which no stored template has.
var shippedTemplates = []report.Template{report.TemplateClient, report.TemplateTechnical, report.TemplateExecutive}

func shippedID(i int) int64 { return int64(-i - 1) }

func shippedByID(id int64) (report.Template, bool) {
	i := int(-id - 1)
	if i < 0 || i >= len(shippedTemplates) {
		return "", false
	}
	return shippedTemplates[i], true
}

var (
	errTemplateGone    = errors.New("the report template was not found")
	errTemplateChanged = errors.New("the template was changed or deleted elsewhere; reload it before saving")
)

func templateLayout(input model.ReportTemplateInput) (name, description string, layout report.Layout, err error) {
	layout = report.Layout{
		Cover: input.Cover, Accent: input.Accent, Footer: input.Footer, Sections: inputSections(input.Sections, 0),
	}
	if name, description, err = report.NormalizeName(input.Name, input.Description); err != nil {
		return
	}
	err = layout.Normalize()
	return
}

// inputSections stops one level below what a layout allows, so Normalize can name the mistake
// without a deep input being copied.
func inputSections(input []*model.ReportSectionInput, depth int) []report.Section {
	if depth > 2 {
		return nil
	}
	var out []report.Section
	for i, s := range input {
		if i > report.MaxSections {
			break
		}
		section := report.Section{
			ID: s.ID, Type: report.SectionType(s.Type), Title: s.Title, Prompt: s.Prompt, Words: s.Words, Body: s.Body,
			When: report.Condition(s.When), Sections: inputSections(s.Sections, depth+1),
		}
		for _, data := range s.Shows {
			section.Shows = append(section.Shows, report.Data(data))
		}
		if s.Block != nil {
			section.Block = report.Block(*s.Block)
		}
		if s.Severity != nil {
			section.Severity = report.Severity(*s.Severity)
		}
		if s.WhenSeverity != nil {
			section.WhenSeverity = report.Severity(*s.WhenSeverity)
		}
		out = append(out, section)
	}
	return out
}

func modelSections(sections []report.Section) []*model.ReportSection {
	out := make([]*model.ReportSection, 0, len(sections))
	for _, s := range sections {
		section := &model.ReportSection{
			ID: s.ID, Type: model.ReportSectionType(s.Type), Title: s.Title, Prompt: s.Prompt, Words: s.Words, Body: s.Body,
			Shows: make([]model.ReportSectionData, 0, len(s.Shows)), When: model.ReportSectionCondition(s.When),
			Sections: modelSections(s.Sections),
		}
		if s.When == "" {
			section.When = model.ReportSectionConditionAlways
		}
		for _, data := range s.Shows {
			section.Shows = append(section.Shows, model.ReportSectionData(data))
		}
		if s.Block != "" {
			block := model.ReportBlock(s.Block)
			section.Block = &block
		}
		if s.Severity != "" {
			severity := model.FindingSeverity(s.Severity)
			section.Severity = &severity
		}
		if s.WhenSeverity != "" {
			severity := model.FindingSeverity(s.WhenSeverity)
			section.WhenSeverity = &severity
		}
		out = append(out, section)
	}
	return out
}

func shippedDefinition(i int, t report.Template) *model.ReportTemplateDefinition {
	layout, _ := report.Shipped(t)
	name, description := report.ShippedName(t)
	return &model.ReportTemplateDefinition{
		ID: shippedID(i), Template: model.ReportTemplate(t), Name: name, Description: description,
		Sections: modelSections(layout.Sections),
	}
}

func templateDefinition(stored database.ReportTemplate) (*model.ReportTemplateDefinition, error) {
	var layout report.Layout
	if err := json.Unmarshal(stored.Layout, &layout); err != nil {
		return nil, fmt.Errorf("failed to read the report template %d: %w", stored.ID, err)
	}
	definition := &model.ReportTemplateDefinition{
		ID: stored.ID, Template: model.ReportTemplateCustom, Name: stored.Name, Description: stored.Description,
		Revision: int(stored.Revision), Cover: layout.Cover, Accent: layout.Accent, Footer: layout.Footer,
		Sections: modelSections(layout.Sections),
	}
	if stored.UpdatedAt.Valid {
		definition.UpdatedAt = &stored.UpdatedAt.Time
	}
	return definition, nil
}

func templateError(action string, err error) error {
	var stored *pq.Error
	if errors.As(err, &stored) && stored.Code.Name() == "unique_violation" {
		return errors.New("you already have a report template with this name")
	}
	return fmt.Errorf("failed to %s the report template: %w", action, err)
}

func (r *Resolver) storeReportTemplate(
	ctx context.Context, uid int64, name, description string, layout report.Layout,
) (*model.ReportTemplateDefinition, error) {
	stored, err := r.DB.GetUserReportTemplates(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("failed to get the report templates: %w", err)
	}
	if len(stored) >= maxReportTemplates {
		return nil, fmt.Errorf("you can have at most %d report templates", maxReportTemplates)
	}
	encoded, err := json.Marshal(layout)
	if err != nil {
		return nil, fmt.Errorf("failed to encode the report template: %w", err)
	}
	created, err := r.DB.CreateReportTemplate(ctx, database.CreateReportTemplateParams{
		Name: name, Description: description, Layout: encoded, UserID: uid,
	})
	if err != nil {
		return nil, templateError("add", err)
	}
	return templateDefinition(created)
}

// importReportTemplate stores an exported file beside the templates the user already has.
func (r *Resolver) importReportTemplate(ctx context.Context, uid int64, content string) (*model.ReportTemplateDefinition, error) {
	file, err := report.DecodeTemplateFile([]byte(content))
	if err != nil {
		return nil, err
	}
	name, description, err := report.NormalizeName(file.Name, file.Description)
	if err != nil {
		return nil, err
	}
	if err := file.Normalize(); err != nil {
		return nil, err
	}
	stored, err := r.DB.GetUserReportTemplates(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("failed to get the report templates: %w", err)
	}
	return r.storeReportTemplate(ctx, uid, freeName(name, stored), description, file.Layout)
}

func freeName(name string, stored []database.ReportTemplate) string {
	taken := make(map[string]bool, len(stored))
	for _, t := range stored {
		taken[t.Name] = true
	}
	free := name
	for i := 2; taken[free]; i++ {
		suffix := fmt.Sprintf(" (%d)", i)
		runes := []rune(name)
		free = strings.TrimSpace(string(runes[:min(len(runes), report.MaxTemplateName-len(suffix))])) + suffix
	}
	return free
}

func (r *Resolver) exportReportTemplate(ctx context.Context, uid, templateID int64) (string, error) {
	var file report.TemplateFile
	if t, ok := shippedByID(templateID); ok {
		file.Layout, _ = report.Shipped(t)
		file.Name, file.Description = report.ShippedName(t)
	} else {
		stored, err := r.userReportTemplate(ctx, uid, templateID)
		if err != nil {
			return "", err
		}
		if err := json.Unmarshal(stored.Layout, &file.Layout); err != nil {
			return "", fmt.Errorf("failed to read the report template: %w", err)
		}
		file.Name, file.Description = stored.Name, stored.Description
	}
	data, err := file.Encode()
	return string(data), err
}

func (r *Resolver) userReportTemplate(ctx context.Context, uid, templateID int64) (database.ReportTemplate, error) {
	stored, err := r.DB.GetUserReportTemplate(ctx, database.GetUserReportTemplateParams{ID: templateID, UserID: uid})
	if errors.Is(err, sql.ErrNoRows) {
		return stored, errTemplateGone
	}
	if err != nil {
		return stored, fmt.Errorf("failed to get the report template: %w", err)
	}
	return stored, nil
}

// chooseReportTemplate copies the layout of a template of the caller into the request.
func (r *Resolver) chooseReportTemplate(ctx context.Context, templateID *int64, request *controller.ReportRequest) error {
	if request.Template != report.TemplateCustom {
		if templateID != nil {
			return errors.New("a template id belongs to the custom template only")
		}
		return nil
	}
	if templateID == nil {
		return errors.New("choose the template of the report")
	}
	uid, _, err := validatePermission(ctx, "settings.report_templates.view")
	if err != nil {
		return err
	}
	stored, err := r.userReportTemplate(ctx, uid, *templateID)
	if err != nil {
		return err
	}
	var layout report.Layout
	if err := json.Unmarshal(stored.Layout, &layout); err != nil {
		return fmt.Errorf("failed to read the report template: %w", err)
	}
	request.Layout, request.TemplateName = &layout, stored.Name
	return nil
}
