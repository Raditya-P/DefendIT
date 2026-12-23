import { severityLabels } from '@/features/reports/report-labels';
import { ReportSectionCondition, ReportSectionType } from '@/graphql/types';
import { t } from '@/lib/i18n';

import type { SectionFormValues } from './template-form';

import { blockLabels, sectionTypeLabels } from './template-form';

type OutlineSection = Omit<SectionFormValues, 'sections'> & { sections?: OutlineSection[] };

const note = (section: OutlineSection): string => {
    const parts = [sectionTypeLabels[section.type].label];

    if (section.type === ReportSectionType.Repeated) {
        parts.push(t('{label} and higher', { label: severityLabels[section.severity].label }));
    }

    if (section.when === ReportSectionCondition.Findings) {
        parts.push(t('only with findings'));
    } else if (section.when === ReportSectionCondition.Severity) {
        parts.push(
            t('only with {label} or worse', { label: severityLabels[section.whenSeverity].label.toLowerCase() }),
        );
    }

    return parts.join(' · ');
};

const heading = (section: OutlineSection): string =>
    section.title.trim() ||
    (section.type === ReportSectionType.Generated ? blockLabels[section.block].heading : t('Untitled section'));

export function TemplateOutline({ sections, title }: { sections: SectionFormValues[]; title: string }) {
    return (
        <section
            aria-label={t('Outline of the report')}
            className="flex flex-col gap-3 rounded-lg border p-4"
        >
            <h2 className="text-sm font-semibold">{t('Outline')}</h2>
            <p className="text-base font-semibold wrap-break-word">{title || t('Title of the report')}</p>
            {sections.length > 0 ? (
                <ol className="flex flex-col gap-3">
                    {sections.map((section, index) => (
                        <Entry
                            key={index}
                            section={section}
                        />
                    ))}
                </ol>
            ) : (
                <p className="text-muted-foreground text-sm">{t('No sections yet.')}</p>
            )}
        </section>
    );
}

function Entry({ section }: { section: OutlineSection }) {
    return (
        <li>
            <p className="text-sm font-medium wrap-break-word">{heading(section)}</p>
            <p className="text-muted-foreground text-xs">{note(section)}</p>
            {!!section.sections?.length && (
                <ol className="border-border mt-2 flex flex-col gap-2 border-l pl-3">
                    {section.sections.map((sub, index) => (
                        <Entry
                            key={index}
                            section={sub}
                        />
                    ))}
                </ol>
            )}
        </li>
    );
}
