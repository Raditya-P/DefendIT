import type { ReactElement } from 'react';

import { describe, expect, it } from 'vitest';

import type { ReportBranding } from './report-pdf';

import {
    breakLongWord,
    columnWidths,
    parseMarkdownTokens,
    PDFReportDocument,
    renderTextWithCJK,
    splitByCJK,
} from './report-pdf';

type CJKElement = ReactElement<{ style: Record<string, string | undefined> }>;

describe('splitByCJK', () => {
    it('returns a single non-CJK segment for plain Latin text', () => {
        expect(splitByCJK('hello world')).toEqual([{ isCJK: false, text: 'hello world' }]);
    });

    it('returns a single CJK segment for Chinese text', () => {
        expect(splitByCJK('中文')).toEqual([{ isCJK: true, text: '中文' }]);
    });

    it('splits mixed Latin and CJK into alternating segments', () => {
        expect(splitByCJK('Hello 世界 ok')).toEqual([
            { isCJK: false, text: 'Hello ' },
            { isCJK: true, text: '世界' },
            { isCJK: false, text: ' ok' },
        ]);
    });

    it('detects Japanese kana as CJK', () => {
        expect(splitByCJK('あいうカ')).toEqual([{ isCJK: true, text: 'あいうカ' }]);
    });

    it('detects Korean hangul as CJK even though NotoSansSC cannot render it', () => {
        expect(splitByCJK('한국어')).toEqual([{ isCJK: true, text: '한국어' }]);
    });

    it('treats CJK punctuation as CJK', () => {
        expect(splitByCJK('「x」')).toEqual([
            { isCJK: true, text: '「' },
            { isCJK: false, text: 'x' },
            { isCJK: true, text: '」' },
        ]);
    });

    it('falls back to a single empty non-CJK segment for empty input', () => {
        expect(splitByCJK('')).toEqual([{ isCJK: false, text: '' }]);
    });
});

describe('renderTextWithCJK', () => {
    it('returns the raw string when there is no CJK to split', () => {
        expect(renderTextWithCJK('plain text', 'Base', 'Bold', 'k')).toBe('plain text');
    });

    it('renders CJK on NotoSansSC and Latin on the base family', () => {
        const out = renderTextWithCJK('A中', 'Base', 'Bold', 'k') as CJKElement[];
        expect(out.map((element) => element.props.style.fontFamily)).toEqual(['Base', 'NotoSansSC']);
    });

    it('bolds only the Latin segment and keeps CJK on NotoSansSC when bold', () => {
        const out = renderTextWithCJK('A中', 'Base', 'Bold', 'k', true) as CJKElement[];
        expect(out[0]?.props.style).toMatchObject({ fontFamily: 'Bold', fontWeight: 'bold' });
        expect(out[1]?.props.style).toEqual({ fontFamily: 'NotoSansSC' });
    });
});

describe('breakLongWord', () => {
    it('keeps an ordinary word whole', () => {
        expect(breakLongWord('internationalization')).toEqual(['internationalization']);
    });

    it('lets a long word break without a hyphen', () => {
        expect(breakLongWord('https://a.example/0123456789')).toEqual([
            'https://',
            '',
            'a.exampl',
            '',
            'e/012345',
            '',
            '6789',
        ]);
    });
});

describe('columnWidths', () => {
    it('gives a column more room for a longer cell', () => {
        const [narrow, wide] = columnWidths([
            ['#', 'Affected'],
            ['1', 'the staging host of the shop'],
        ]);

        expect(wide).toBeGreaterThan(Number(narrow) * 3);
    });

    it('shares out the whole width of the page', () => {
        const widths = columnWidths([
            ['a', 'b', 'c'],
            ['x'.repeat(5000), 'short', ''],
        ]);

        expect(widths.reduce((sum, width) => sum + width, 0)).toBeCloseTo(100, 6);
        expect(Math.min(...widths)).toBeGreaterThan(4);
    });
});

describe('parseMarkdownTokens', () => {
    const textOf = (markdown: string) => parseMarkdownTokens(markdown).map(({ inlineTokens }) => inlineTokens);

    it('keeps every cell of a table, header first', () => {
        const [table] = parseMarkdownTokens('| Host | Port |\n|---|---|\n| **a** | 80 |\n| b \\| c | 443 |');

        expect(table?.type).toBe('table');
        expect(table?.rows).toEqual([
            [[{ text: 'Host', type: 'text' }], [{ text: 'Port', type: 'text' }]],
            [[{ bold: true, text: 'a', type: 'text' }], [{ text: '80', type: 'text' }]],
            [[{ text: 'b | c', type: 'text' }], [{ text: '443', type: 'text' }]],
        ]);
    });

    it('carries the style of an outer mark into the inner one', () => {
        expect(textOf('**all of *this***')).toEqual([
            [
                { bold: true, text: 'all of ', type: 'text' },
                { bold: true, italic: true, text: 'this', type: 'text' },
            ],
        ]);
    });

    it('prints an entity and an escaped character as the character they stand for', () => {
        expect(
            textOf('a &lt;b&gt; \\*c\\*')
                .flat()
                .map((token) => token?.text)
                .join(''),
        ).toBe('a <b> *c*');
    });

    it('prints an entity inside code as it was written', () => {
        expect(textOf('`a &amp; b`')).toEqual([[{ code: true, text: 'a &amp; b', type: 'text' }]]);
    });

    it('keeps the level and the number of each list item', () => {
        const [list] = parseMarkdownTokens('3. first\n   - inner\n4. second');

        expect(list?.items?.map(({ inlineTokens, level, marker }) => [marker, level, inlineTokens[0]?.text])).toEqual([
            ['3.', 0, 'first'],
            ['•', 1, 'inner'],
            ['4.', 0, 'second'],
        ]);
    });

    it('keeps a quoted paragraph', () => {
        expect(textOf('> quoted')).toEqual([[{ text: 'quoted', type: 'text' }]]);
    });

    it('prints a tab in code as spaces', () => {
        expect(parseMarkdownTokens('```\na\tb\n```')).toEqual([{ content: 'a    b', type: 'code' }]);
    });
});

describe('PDFReportDocument', () => {
    const page = (branding?: ReportBranding) => {
        const { children } = PDFReportDocument({ branding, content: '# Title\n\n### Part' }).props;

        return JSON.stringify(children);
    };

    const branding = { accent: '0f766e', footer: 'For Example Ltd only', logo: 'data:image/png;base64,AAAA' };

    it('puts the logo, the footer and the color of the branding on the page', () => {
        const html = page(branding);

        expect(html).toContain('data:image/png;base64,AAAA');
        expect(html).toContain('For Example Ltd only');
        expect(html.match(/"color":"#0f766e"/g)).toHaveLength(1);
    });

    it('falls back to the default color when the accent is not one', () => {
        expect(page({ ...branding, accent: 'red;' })).toContain('"color":"#CE1126"');
    });

    // The renderer drops a fixed footer from a page that sets a line height.
    it('sets no line height on a page with a footer', () => {
        const { children } = PDFReportDocument({ branding, content: '' }).props;

        expect(Object.assign({}, ...children.props.style)).not.toHaveProperty('lineHeight');
    });
});
