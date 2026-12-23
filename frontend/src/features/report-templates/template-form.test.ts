import { describe, expect, it } from 'vitest';

import { ReportBlock, ReportSectionCondition, ReportSectionType, ReportTemplate } from '@/graphql/types';

import { copyName, newSection, templateSchema, toFormValues, toTemplateInput, unknownVariable } from './template-form';

const valid = () => ({
    accent: '',
    cover: '',
    description: '',
    footer: '',
    name: 'Board',
    sections: [{ ...newSection(ReportSectionType.Written), prompt: 'Sum up.', title: 'Summary' }],
});

const issues = (value: unknown): string[] =>
    templateSchema.safeParse(value).error?.issues.map((issue) => `${issue.path.join('.')}: ${issue.message}`) ?? [];

describe('templateSchema', () => {
    it('accepts a complete template', () => {
        expect(issues(valid())).toEqual([]);
    });

    it('asks what each type of section needs', () => {
        const template = {
            ...valid(),
            sections: [
                { ...newSection(ReportSectionType.Written), title: 'A', words: '10' },
                { ...newSection(ReportSectionType.Text), title: 'B' },
                newSection(ReportSectionType.Generated),
            ],
        };

        expect(issues(template)).toEqual([
            'sections.0.prompt: Say what the model should write',
            'sections.0.words: Length must be 30 to 2000 words',
            'sections.1.body: Write the text',
        ]);
    });

    it('refuses an unknown variable and variables in the footer', () => {
        const template = {
            ...valid(),
            cover: '{{compny}}',
            footer: '{{company}}',
        };

        expect(issues(template)).toEqual([
            'cover: Unknown variable {{compny}}',
            'footer: The footer cannot use variables',
        ]);
    });

    it('counts subsections against the section limit', () => {
        const sub = { ...newSection(ReportSectionType.Generated), sections: undefined };
        const template = {
            ...valid(),
            sections: [{ ...newSection(ReportSectionType.Text), sections: Array(40).fill(sub), title: 'All' }],
        };

        expect(issues(template)).toContain('sections: A template has at most 40 sections');
    });
});

describe('unknownVariable', () => {
    it.each([
        ['{{company}} and {{ findings.total }}', undefined],
        ['`{{nope}}` and\n```\n{{nope}}\n```', undefined],
        ['{{findings}}', '{{findings}}'],
    ])('of %j is %s', (text, expected) => {
        expect(unknownVariable(text)).toBe(expected);
    });
});

describe('toTemplateInput', () => {
    it('sends only the fields the type of a section uses', () => {
        const [written, text, block] = toTemplateInput({
            ...valid(),
            sections: [
                { ...newSection(ReportSectionType.Written), body: 'left over', prompt: 'P', title: ' A ' },
                { ...newSection(ReportSectionType.Text), body: 'B', prompt: 'left over', title: 'B' },
                { ...newSection(ReportSectionType.Generated), block: ReportBlock.Work },
            ],
        }).sections;

        expect(written).toMatchObject({ block: null, body: '', prompt: 'P', title: 'A', words: 200 });
        expect(text).toMatchObject({ body: 'B', prompt: '', shows: [], words: 0 });
        expect(block).toMatchObject({ block: ReportBlock.Work, severity: null, words: 0 });
    });

    it('gives a saved template back as it was', () => {
        const section = {
            block: null,
            body: '',
            id: 's1',
            prompt: 'P',
            severity: null,
            shows: [],
            title: 'T',
            type: ReportSectionType.Written,
            when: ReportSectionCondition.Always,
            whenSeverity: null,
            words: 120,
        };
        const saved = {
            accent: '#112233',
            cover: 'C',
            description: 'D',
            footer: 'F',
            id: '1',
            name: 'N',
            revision: 2,
            sections: [{ ...section, sections: [] }],
            template: ReportTemplate.Custom,
            updatedAt: null,
        };

        const { accent, cover, description, footer, name, sections } = saved;

        expect(toTemplateInput(toFormValues(saved))).toEqual({ accent, cover, description, footer, name, sections });
    });
});

describe('copyName', () => {
    it('finds a free name', () => {
        expect(copyName('Board', ['Copy of Board', 'Copy of Board (2)'])).toBe('Copy of Board (3)');
    });

    it('stays within the name limit', () => {
        expect(copyName('x'.repeat(100), [])).toHaveLength(100);
    });
});
