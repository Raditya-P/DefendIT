import { z } from 'zod';

import type { ReportSectionInput, ReportTemplateFragmentFragment, ReportTemplateInput } from '@/graphql/types';

import {
    FindingSeverity,
    ReportBlock,
    ReportSectionCondition,
    ReportSectionData,
    ReportSectionType,
} from '@/graphql/types';
import { t } from '@/lib/i18n';

// MUST stay in sync with the backend: backend/pkg/report/template.go.
export const SECTION_LIMIT = 40;
export const TITLE_LIMIT = 200;
export const PROMPT_LIMIT = 2000;
export const BODY_LIMIT = 20_000;
export const COVER_LIMIT = 300;
export const FOOTER_LIMIT = 200;
export const NAME_LIMIT = 100;
export const DESCRIPTION_LIMIT = 500;
export const MIN_WORDS = 30;
export const MAX_WORDS = 2000;
export const DEFAULT_WORDS = 200;

export const VARIABLES = [
    'company',
    'client',
    'flow',
    'title',
    'date',
    'language',
    'findings.total',
    'findings.critical',
    'findings.high',
    'findings.medium',
    'findings.low',
    'findings.info',
];

export const blockLabels: Record<ReportBlock, { heading: string; label: string }> = {
    [ReportBlock.Contents]: { heading: t('Contents'), label: t('Table of contents') },
    [ReportBlock.Coverage]: { heading: t('What Was Not Tested'), label: t('What was not tested') },
    [ReportBlock.Evidence]: { heading: t('Appendix C. Evidence'), label: t('Appendix of evidence') },
    [ReportBlock.FindingList]: { heading: t('All Findings'), label: t('List of all findings') },
    [ReportBlock.Findings]: { heading: t('Findings'), label: t('Finding chapters') },
    [ReportBlock.Overview]: { heading: t('Results at a Glance'), label: t('Overview') },
    [ReportBlock.RemediationPlan]: { heading: t('Remediation Plan'), label: t('Remediation plan') },
    [ReportBlock.SeverityScale]: { heading: t('Appendix A. Severity Scale'), label: t('Severity scale') },
    [ReportBlock.Work]: { heading: t('Appendix B. Work Performed'), label: t('Work performed') },
};

export const sectionTypeLabels: Record<ReportSectionType, { description: string; label: string }> = {
    [ReportSectionType.Generated]: {
        description: t('Built from the records of the flow. No model writes it.'),
        label: t('Generated block'),
    },
    [ReportSectionType.Repeated]: {
        description: t('The model writes it once for every finding of a severity or higher.'),
        label: t('Repeated per finding'),
    },
    [ReportSectionType.Text]: { description: t('Your own Markdown with variables.'), label: t('Fixed text') },
    [ReportSectionType.Written]: {
        description: t('The model writes it from your prompt.'),
        label: t('Written by the model'),
    },
};

export const dataLabels: Record<ReportSectionData, string> = {
    [ReportSectionData.Findings]: t('Findings'),
    [ReportSectionData.Results]: t('Results of the tasks'),
    [ReportSectionData.Scope]: t('Scope'),
    [ReportSectionData.Statistics]: t('Statistics'),
};

export const conditionLabels: Record<ReportSectionCondition, string> = {
    [ReportSectionCondition.Always]: t('Always'),
    [ReportSectionCondition.Findings]: t('Only when there are findings'),
    [ReportSectionCondition.Severity]: t('Only with a finding of a severity or higher'),
};

/** A section whose own type may hold subsections. */
export const canNest = (type: ReportSectionType): boolean =>
    type === ReportSectionType.Written || type === ReportSectionType.Text;

const CODE_SPANS = /```[\s\S]*?(?:```|$)|~~~[\s\S]*?(?:~~~|$)|`[^`\n]*`/g;

/** The first `{{…}}` outside code that names no variable. */
export const unknownVariable = (text: string): string | undefined =>
    (text.replaceAll(CODE_SPANS, ' ').match(/\{\{[^{}]*\}\}/g) ?? []).find((use) => {
        const name = /^\{\{\s*([a-z.]+)\s*\}\}$/.exec(use)?.[1];

        return !name || !VARIABLES.includes(name);
    });

const maxText = (name: string, limit: number) =>
    z.string().max(limit, { message: t('{name} must not exceed {limit} characters', { limit, name }) });

const variables = (context: z.RefinementCtx, value: string, path: (number | string)[]) => {
    const unknown = unknownVariable(value);

    if (unknown) {
        context.addIssue({ code: 'custom', message: t('Unknown variable {unknown}', { unknown }), path });
    }
};

const leafShape = {
    block: z.enum(ReportBlock),
    body: z.string(),
    id: z.string(),
    prompt: z.string(),
    severity: z.enum(FindingSeverity),
    shows: z.array(z.enum(ReportSectionData)),
    title: maxText(t('Title'), TITLE_LIMIT),
    type: z.enum(ReportSectionType),
    when: z.enum(ReportSectionCondition),
    whenSeverity: z.enum(FindingSeverity),
    words: z.string(),
};

type LeafValues = z.infer<z.ZodObject<typeof leafShape>>;

const checkSection = (section: LeafValues & { sections?: unknown[] }, context: z.RefinementCtx) => {
    const required = (value: string, path: string, message: string) => {
        if (!value.trim()) {
            context.addIssue({ code: 'custom', message, path: [path] });
        }
    };

    const limit = (value: string, path: string, name: string, size: number) => {
        if (value.length > size) {
            context.addIssue({
                code: 'custom',
                message: t('{name} must not exceed {size} characters', { name, size }),
                path: [path],
            });
        }
    };

    variables(context, section.title, ['title']);

    if (section.type !== ReportSectionType.Generated) {
        required(section.title, 'title', t('Give the section a title'));
    }

    if (section.type === ReportSectionType.Written || section.type === ReportSectionType.Repeated) {
        required(section.prompt, 'prompt', t('Say what the model should write'));
        limit(section.prompt, 'prompt', t('Prompt'), PROMPT_LIMIT);

        const words = Number(section.words);

        if (!Number.isInteger(words) || words < MIN_WORDS || words > MAX_WORDS) {
            context.addIssue({
                code: 'custom',
                message: t('Length must be {min} to {limit} words', { limit: MAX_WORDS, min: MIN_WORDS }),
                path: ['words'],
            });
        }
    }

    if (section.type === ReportSectionType.Text) {
        if (!section.sections?.length) {
            required(section.body, 'body', t('Write the text'));
        }

        limit(section.body, 'body', t('Text'), BODY_LIMIT);
        variables(context, section.body, ['body']);
    }
};

const leafSchema = z.object(leafShape).superRefine(checkSection);
const sectionSchema = z.object({ ...leafShape, sections: z.array(leafSchema) }).superRefine(checkSection);

export const countSections = (sections: { sections?: unknown[] }[]): number =>
    sections.reduce((total, section) => total + 1 + (section.sections?.length ?? 0), 0);

export const templateSchema = z
    .object({
        accent: z
            .string()
            .trim()
            .regex(/^(#?[\da-f]{6})?$/i, { message: t('Use a color like #CE1126') }),
        cover: maxText(t('Cover title'), COVER_LIMIT),
        description: maxText(t('Description'), DESCRIPTION_LIMIT),
        footer: maxText(t('Footer'), FOOTER_LIMIT),
        name: z
            .string()
            .trim()
            .min(1, { message: t('Give the template a name') })
            .max(NAME_LIMIT, { message: t('Name must not exceed {limit} characters', { limit: NAME_LIMIT }) }),
        sections: z.array(sectionSchema).min(1, { message: t('Add at least one section') }),
    })
    .superRefine((template, context) => {
        variables(context, template.cover, ['cover']);

        if (/\{\{[^{}]*\}\}/.test(template.footer)) {
            context.addIssue({ code: 'custom', message: t('The footer cannot use variables'), path: ['footer'] });
        }

        if (countSections(template.sections) > SECTION_LIMIT) {
            context.addIssue({
                code: 'custom',
                message: t('A template has at most {limit} sections', { limit: SECTION_LIMIT }),
                path: ['sections'],
            });
        }
    });

export type SectionFormValues = z.infer<typeof sectionSchema>;
export type TemplateFormValues = z.infer<typeof templateSchema>;

type LeafData = SectionData['sections'][number];
type SectionData = ReportTemplateFragmentFragment['sections'][number];

/** A new section; the fields its type does not use keep their defaults for when the type is switched. */
export const newSection = (type: ReportSectionType): SectionFormValues => ({
    block: ReportBlock.Overview,
    body: '',
    id: '',
    prompt: '',
    sections: [],
    severity: FindingSeverity.High,
    shows: Object.values(ReportSectionData),
    title: '',
    type,
    when: ReportSectionCondition.Always,
    whenSeverity: FindingSeverity.High,
    words: String(DEFAULT_WORDS),
});

const leafValues = (section: LeafData): Omit<SectionFormValues, 'sections'> => {
    const blank = newSection(section.type);

    return {
        block: section.block ?? blank.block,
        body: section.body,
        id: section.id,
        prompt: section.prompt,
        severity: section.severity ?? blank.severity,
        shows: section.type === ReportSectionType.Written ? section.shows : blank.shows,
        title: section.title,
        type: section.type,
        when: section.when,
        whenSeverity: section.whenSeverity ?? blank.whenSeverity,
        words: section.words ? String(section.words) : blank.words,
    };
};

export const emptyTemplate = (): TemplateFormValues => ({
    accent: '',
    cover: '',
    description: '',
    footer: '',
    name: '',
    sections: [],
});

export const toFormValues = (template: ReportTemplateFragmentFragment): TemplateFormValues => ({
    accent: template.accent,
    cover: template.cover,
    description: template.description,
    footer: template.footer,
    name: template.name,
    sections: template.sections.map((section) => ({
        ...leafValues(section),
        sections: section.sections.map((sub) => ({ ...leafValues(sub), sections: [] })),
    })),
});

const toSectionInput = (section: Omit<SectionFormValues, 'sections'>, subsections: ReportSectionInput[]) => {
    const written = section.type === ReportSectionType.Written || section.type === ReportSectionType.Repeated;

    return {
        block: section.type === ReportSectionType.Generated ? section.block : null,
        body: section.type === ReportSectionType.Text ? section.body : '',
        id: section.id,
        prompt: written ? section.prompt : '',
        sections: canNest(section.type) ? subsections : [],
        severity: section.type === ReportSectionType.Repeated ? section.severity : null,
        shows: section.type === ReportSectionType.Written ? section.shows : [],
        title: section.title.trim(),
        type: section.type,
        when: section.when,
        whenSeverity: section.when === ReportSectionCondition.Severity ? section.whenSeverity : null,
        words: written ? Number(section.words) : 0,
    } satisfies ReportSectionInput;
};

export const toTemplateInput = (values: TemplateFormValues): ReportTemplateInput => ({
    accent: values.accent.trim(),
    cover: values.cover.trim(),
    description: values.description.trim(),
    footer: values.footer.trim(),
    name: values.name.trim(),
    sections: values.sections.map(({ sections, ...section }) =>
        toSectionInput(
            section,
            sections.map((sub) => toSectionInput(sub, [])),
        ),
    ),
});

/** A name no template of the list has, for a copy. */
export const copyName = (name: string, taken: readonly string[]): string => {
    const base = t('Copy of {name}', { name });

    for (let i = 1; ; i += 1) {
        const suffix = i === 1 ? '' : ` (${i})`;
        const candidate = `${base.slice(0, NAME_LIMIT - suffix.length).trimEnd()}${suffix}`;

        if (!taken.includes(candidate)) {
            return candidate;
        }
    }
};
