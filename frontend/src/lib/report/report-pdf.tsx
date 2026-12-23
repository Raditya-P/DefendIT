import { Document, Font, Image, Page, pdf, StyleSheet, Text, View } from '@react-pdf/renderer';
import { marked, type Token, type Tokens } from 'marked';

import type { ReportBrandingFragmentFragment } from '@/graphql/types';

import { Log } from '@/lib/log';

const CJK_RE =
    /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Bopomofo}\u3000-\u303f\uff00-\uffef]+/gu;
const HAS_CJK_RE =
    /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}\p{Script=Hangul}\p{Script=Bopomofo}\u3000-\u303f\uff00-\uffef]/u;

const LONGEST_UNBROKEN_WORD = 24;

// Words are kept whole, but a URL or a hash wider than its column would run over the next one.
// The empty part after each piece is what keeps the renderer from printing a hyphen at the break.
export const breakLongWord = (word: string): string[] => {
    if (word.length <= LONGEST_UNBROKEN_WORD) {
        return [word];
    }

    return (word.match(/.{1,8}/gsu) ?? [word]).flatMap((piece, index) => (index === 0 ? [piece] : ['', piece]));
};

let hasBaseFonts = false;
let hasCJKFonts = false;

const registerBaseFonts = (): void => {
    if (hasBaseFonts) {
        return;
    }

    Font.register({
        family: 'NotoSans',
        fonts: [
            { fontStyle: 'normal', fontWeight: 'normal', src: '/fonts/NotoSans-Regular.ttf' },
            { fontStyle: 'normal', fontWeight: 'bold', src: '/fonts/NotoSans-Bold.ttf' },
            { fontStyle: 'italic', fontWeight: 'normal', src: '/fonts/NotoSans-Italic.ttf' },
            { fontStyle: 'italic', fontWeight: 'bold', src: '/fonts/NotoSans-BoldItalic.ttf' },
        ],
    });

    Font.register({
        family: 'NotoSansMono',
        fonts: [
            { fontStyle: 'normal', fontWeight: 'normal', src: '/fonts/NotoSansMono-Regular.ttf' },
            { fontStyle: 'normal', fontWeight: 'bold', src: '/fonts/NotoSansMono-Bold.ttf' },
        ],
    });

    Font.registerHyphenationCallback(breakLongWord);

    hasBaseFonts = true;
};

const registerCJKFonts = (): void => {
    if (hasCJKFonts) {
        return;
    }

    // NotoSansSC covers Han, kana and Bopomofo but NOT Hangul, so Korean text
    // renders as missing-glyph boxes. TODO: register NotoSansKR and route Hangul segments to it.
    Font.register({
        family: 'NotoSansSC',
        fonts: [
            { fontStyle: 'normal', fontWeight: 'normal', src: '/fonts/NotoSansSC-Regular.otf' },
            { fontStyle: 'normal', fontWeight: 'bold', src: '/fonts/NotoSansSC-Bold.otf' },
        ],
    });

    hasCJKFonts = true;
};

const ensureFonts = (content: string): void => {
    registerBaseFonts();

    if (HAS_CJK_RE.test(content)) {
        registerCJKFonts();
    }
};

interface TextSegment {
    isCJK: boolean;
    text: string;
}

/**
 * Splits a string into alternating non-CJK and CJK segments so each segment
 * can be rendered with the appropriate font family.
 */
export const splitByCJK = (text: string): TextSegment[] => {
    const segments: TextSegment[] = [];
    let lastIndex = 0;

    CJK_RE.lastIndex = 0;

    let match: null | RegExpExecArray;

    while ((match = CJK_RE.exec(text)) !== null) {
        if (match.index > lastIndex) {
            segments.push({ isCJK: false, text: text.slice(lastIndex, match.index) });
        }

        segments.push({ isCJK: true, text: match[0] });
        lastIndex = match.index + match[0].length;
    }

    if (lastIndex < text.length) {
        segments.push({ isCJK: false, text: text.slice(lastIndex) });
    }

    return segments.length > 0 ? segments : [{ isCJK: false, text }];
};

const pdfStyles = StyleSheet.create({
    bold: {
        fontWeight: 'bold',
    },
    code: {
        color: '#dc2626',
        fontFamily: 'NotoSansMono',
        fontSize: 9,
        fontWeight: 'bold',
    },
    codeBlock: {
        backgroundColor: '#1e293b',
        borderColor: '#334155',
        borderRadius: 4,
        borderWidth: 1,
        marginTop: 4,
        padding: 8,
    },
    // Padding on the text itself is not counted where it breaks, which cuts a line in half.
    codeBlockText: {
        color: '#e2e8f0',
        fontFamily: 'NotoSansMono',
        fontSize: 8.5,
        lineHeight: 1.4,
    },
    footer: {
        bottom: 20,
        color: '#64748b',
        flexDirection: 'row',
        fontSize: 8,
        justifyContent: 'space-between',
        left: 40,
        position: 'absolute',
        right: 40,
    },
    h1: {
        color: '#0f172a',
        fontSize: 16,
        fontWeight: 'bold',
        marginBottom: 10,
        marginTop: 0,
    },
    h2: {
        borderBottomColor: '#e2e8f0',
        borderBottomWidth: 1,
        color: '#1e293b',
        fontSize: 14,
        fontWeight: 'bold',
        marginBottom: 8,
        marginTop: 12,
        paddingBottom: 4,
    },
    h3: {
        color: '#334155',
        fontSize: 13,
        fontWeight: 'bold',
        marginBottom: 6,
        marginTop: 10,
    },
    h4: {
        color: '#475569',
        fontSize: 12,
        fontWeight: 'bold',
        marginBottom: 5,
        marginTop: 8,
    },
    h5: {
        color: '#64748b',
        fontSize: 11,
        fontWeight: 'bold',
        marginBottom: 4,
        marginTop: 6,
    },
    h6: {
        color: '#94a3b8',
        fontSize: 10,
        fontWeight: 'bold',
        marginBottom: 4,
        marginTop: 6,
    },
    hr: {
        borderBottomColor: '#cbd5e1',
        borderBottomWidth: 1,
        marginBottom: 12,
        marginTop: 12,
    },
    italic: {
        fontStyle: 'italic',
    },
    link: {
        color: '#2563eb',
        fontWeight: 'semibold',
        textDecoration: 'underline',
    },
    list: {
        marginLeft: 0,
        marginTop: 6,
    },
    listBullet: {
        color: '#64748b',
        fontSize: 9,
        marginRight: 8,
        minWidth: 20,
    },
    listContent: {
        color: '#334155',
        flex: 1,
        fontSize: 10,
        lineHeight: 1.5,
    },
    listItem: {
        alignItems: 'flex-start',
        flexDirection: 'row',
        marginBottom: 4,
        marginLeft: 16,
    },
    logo: {
        alignSelf: 'flex-start',
        height: 48,
        marginBottom: 24,
        maxWidth: 240,
        objectFit: 'contain',
        objectPosition: 'left',
    },
    page: {
        backgroundColor: '#ffffff',
        color: '#334155',
        fontFamily: 'NotoSans',
        fontSize: 10,
        padding: 40,
    },
    pageWithFooter: {
        paddingBottom: 56,
    },
    // A page with a line height prints neither its fixed footer nor its page numbers.
    pageWithoutFooter: {
        lineHeight: 1.5,
    },
    paragraph: {
        color: '#475569',
        lineHeight: 1.6,
        marginBottom: 8,
        textAlign: 'justify',
    },
    table: {
        marginTop: 4,
    },
    tableCell: {
        borderColor: '#cbd5e1',
        fontSize: 8.5,
        lineHeight: 1.4,
        padding: 4,
    },
    tableHeader: {
        backgroundColor: '#f1f5f9',
        color: '#0f172a',
        fontWeight: 'bold',
    },
    tableRow: {
        borderColor: '#cbd5e1',
        borderWidth: 1,
        flexDirection: 'row',
    },
});

// @react-pdf/renderer has spotty emoji glyph support — substitute readable text tags instead.
const emojiMap: Record<string, string> = {
    '⏳': '[WAIT]',
    '⚠️': '[WARN]',
    '⚡': '[RUN]',
    '✅': '[OK]',
    '✨': '[NEW]',
    '❌': '[FAIL]',
    '🎯': '[TARGET]',
    '🐛': '[BUG]',
    '💡': '[IDEA]',
    '📊': '[DATA]',
    '📝': '[NOTE]',
    '🔍': '[SEARCH]',
    '🔐': '[SEC]',
    '🔧': '[TOOL]',
    '🚀': '[START]',
};

const replaceEmojis = (text: string): string => {
    let result = text;

    for (const [emoji, replacement] of Object.entries(emojiMap)) {
        result = result.replaceAll(emoji, replacement);
    }

    return result;
};

interface InlineToken {
    bold?: boolean;
    code?: boolean;
    italic?: boolean;
    link?: string;
    text: string;
    type: 'text';
}

interface ListItem {
    inlineTokens: InlineToken[];
    level: number;
    marker: string;
}

interface ParsedContent {
    content?: string;
    inlineTokens?: InlineToken[];
    items?: ListItem[];
    level?: number;
    rows?: InlineToken[][][];
    type: string;
    widths?: number[];
}

const ENTITY_RE = /&(?:#\d+|#x[\da-f]+|[a-z][\da-z]*);/gi;

const decodeEntities = (text: string): string =>
    text.replaceAll(
        ENTITY_RE,
        (entity) => new DOMParser().parseFromString(entity, 'text/html').body.textContent || entity,
    );

type InlineStyle = Omit<InlineToken, 'text' | 'type'>;

const flattenInline = (tokens: readonly Token[], style: InlineStyle = {}): InlineToken[] =>
    tokens.flatMap((token): InlineToken[] => {
        switch (token.type) {
            case 'br': {
                return [{ ...style, text: '\n', type: 'text' }];
            }

            case 'codespan': {
                return [{ ...style, code: true, text: replaceEmojis(token.text), type: 'text' }];
            }

            case 'em': {
                return flattenInline(token.tokens ?? [], { ...style, italic: true });
            }

            case 'link': {
                return flattenInline(token.tokens ?? [], { ...style, link: token.href });
            }

            case 'strong': {
                return flattenInline(token.tokens ?? [], { ...style, bold: true });
            }

            default: {
                if ('tokens' in token && token.tokens?.length) {
                    return flattenInline(token.tokens, style);
                }

                const text = 'text' in token && typeof token.text === 'string' ? token.text : token.raw;

                return text ? [{ ...style, text: replaceEmojis(decodeEntities(text)), type: 'text' }] : [];
            }
        }
    });

const flattenList = (list: Tokens.List, level = 0): ListItem[] =>
    list.items.flatMap((item, index) => {
        const marker = list.ordered ? `${Number(list.start || 1) + index}.` : '•';
        const own = item.tokens.filter((token) => token.type !== 'list' && token.type !== 'space');
        const nested = item.tokens.filter((token): token is Tokens.List => token.type === 'list');

        return [
            {
                inlineTokens: own.flatMap((token, position) => [
                    ...(position > 0 ? [{ text: '\n', type: 'text' } as const] : []),
                    ...(token.type === 'code'
                        ? [{ code: true, text: replaceEmojis(token.text), type: 'text' } as const]
                        : flattenInline([token])),
                ]),
                level,
                marker,
            },
            ...nested.flatMap((sublist) => flattenList(sublist, level + 1)),
        ];
    });

const WIDEST_COLUMN = 40;

/** The share of each column, by its longest cell, but never narrower than its longest word needs. */
export const columnWidths = (rows: readonly (readonly string[])[]): number[] => {
    const weights = (rows[0] ?? []).map((_, column) => {
        const cells = rows.map((row) => row[column] ?? '');
        const word = Math.max(...cells.flatMap((cell) => cell.split(/\s+/).map((part) => part.length)));

        return Math.max(
            Math.min(word, LONGEST_UNBROKEN_WORD) + 2,
            Math.min(Math.max(...cells.map((cell) => cell.length)), WIDEST_COLUMN),
        );
    });
    const total = weights.reduce((sum, weight) => sum + weight, 0);

    return weights.map((weight) => (weight / total) * 100);
};

const CHARACTERS_ACROSS_PAGE = 100;
const TALLEST_UNBROKEN_ROW_LINES = 30;

const plainText = (tokens: readonly InlineToken[]): string => tokens.map(({ text }) => text).join('');

// A row that may not break loses its text once it is taller than the page.
const isTallRow = (row: readonly InlineToken[][], widths: readonly number[]): boolean =>
    row.some((cell, column) => {
        const charactersPerLine = Math.max(1, ((widths[column] ?? 0) / 100) * CHARACTERS_ACROSS_PAGE);

        return plainText(cell).length / charactersPerLine > TALLEST_UNBROKEN_ROW_LINES;
    });

export const parseMarkdownTokens = (markdown: string): ParsedContent[] =>
    marked.lexer(markdown).flatMap((token): ParsedContent[] => {
        switch (token.type) {
            case 'code': {
                // The font has no glyph for a tab.
                return [{ content: replaceEmojis(token.text).replaceAll('\t', '    '), type: 'code' }];
            }

            case 'heading': {
                return [{ inlineTokens: flattenInline(token.tokens ?? []), level: token.depth, type: 'heading' }];
            }

            case 'hr': {
                return [{ type: 'hr' }];
            }

            case 'list': {
                return [{ items: flattenList(token as Tokens.List), type: 'list' }];
            }

            case 'space': {
                return [];
            }

            case 'table': {
                const table = token as Tokens.Table;
                const rows = [table.header, ...table.rows].map((row) => row.map((cell) => flattenInline(cell.tokens)));

                return [{ rows, type: 'table', widths: columnWidths(rows.map((row) => row.map(plainText))) }];
            }

            default: {
                const inlineTokens = flattenInline([token]);

                return inlineTokens.length ? [{ inlineTokens, type: 'paragraph' }] : [];
            }
        }
    });

/**
 * Splits CJK segments out so each chunk renders with the matching font family —
 * Noto Sans for Latin/Cyrillic, Noto Sans SC for CJK. CJK fonts have no true italic
 * variant, so italic is dropped for those segments.
 */
export const renderTextWithCJK = (
    text: string,
    baseFamily: string,
    boldFamily: string,
    keyPrefix: string,
    bold = false,
    italic = false,
) => {
    const segments = splitByCJK(text);

    if (segments.length === 1 && !segments[0]?.isCJK) {
        return text;
    }

    return segments.map((seg, idx) => {
        const family = seg.isCJK ? 'NotoSansSC' : bold ? boldFamily : baseFamily;
        const style: Record<string, string> = { fontFamily: family };

        if (bold && !seg.isCJK) {
            style.fontWeight = 'bold';
        }

        if (italic && !seg.isCJK) {
            style.fontStyle = 'italic';
        }

        return (
            <Text
                key={`${keyPrefix}-cjk-${idx}`}
                style={style}
            >
                {seg.text}
            </Text>
        );
    });
};

const renderInlineTokens = (tokens: InlineToken[], keyPrefix: string) => {
    return tokens.map((token, idx) => {
        const textContent = token.text;

        const appliedStyles = [];

        if (token.code) {
            appliedStyles.push(pdfStyles.code);
        }

        if (token.bold) {
            appliedStyles.push(pdfStyles.bold);
        }

        if (token.italic) {
            appliedStyles.push(pdfStyles.italic);
        }

        if (token.link) {
            appliedStyles.push(pdfStyles.link);
        }

        if (appliedStyles.length > 0) {
            const isBold = !!token.bold;
            const isItalic = !!token.italic;
            const isCode = !!token.code;
            const rendered = isCode
                ? textContent
                : renderTextWithCJK(
                      textContent,
                      'NotoSans',
                      'NotoSans',
                      `${keyPrefix}-inline-${idx}`,
                      isBold,
                      isItalic,
                  );

            return (
                <Text
                    key={`${keyPrefix}-inline-${idx}`}
                    style={appliedStyles}
                >
                    {rendered}
                </Text>
            );
        }

        const rendered = renderTextWithCJK(textContent, 'NotoSans', 'NotoSans', `${keyPrefix}-inline-${idx}`);

        if (typeof rendered === 'string') {
            return rendered;
        }

        return <Text key={`${keyPrefix}-inline-${idx}`}>{rendered}</Text>;
    });
};

// A block whose bottom margin does not fit moves to the next page whole and leaves its heading
// behind, so the space after the blocks that may break is an element of its own.
const GAP_AFTER: Record<string, number> = { code: 8, list: 8, table: 10 };

const renderPDFContent = (parsed: ParsedContent[], accent?: string) => {
    const elements = parsed
        .map((item, index) => {
            switch (item.type) {
                case 'code': {
                    if (!item.content) {
                        return null;
                    }

                    return (
                        <View
                            key={`code-${index}`}
                            style={pdfStyles.codeBlock}
                        >
                            <Text style={pdfStyles.codeBlockText}>{item.content}</Text>
                        </View>
                    );
                }

                case 'heading': {
                    if (!item.inlineTokens || item.inlineTokens.length === 0) {
                        return null;
                    }

                    const style =
                        item.level === 1
                            ? pdfStyles.h1
                            : item.level === 2
                              ? pdfStyles.h2
                              : item.level === 3
                                ? pdfStyles.h3
                                : item.level === 4
                                  ? pdfStyles.h4
                                  : item.level === 5
                                    ? pdfStyles.h5
                                    : pdfStyles.h6;

                    return (
                        <Text
                            key={`heading-${index}`}
                            minPresenceAhead={48}
                            style={accent && (item.level ?? 1) <= 2 ? [style, { color: accent }] : style}
                        >
                            {renderInlineTokens(item.inlineTokens, `heading-${index}`)}
                        </Text>
                    );
                }

                case 'hr': {
                    return (
                        <View
                            key={`hr-${index}`}
                            style={pdfStyles.hr}
                        />
                    );
                }

                case 'list': {
                    if (!item.items || item.items.length === 0) {
                        return null;
                    }

                    return (
                        <View
                            key={`list-${index}`}
                            style={pdfStyles.list}
                        >
                            {item.items.map((listItem, li) => (
                                <View
                                    key={`li-${index}-${li}`}
                                    style={[pdfStyles.listItem, { marginLeft: 16 * (listItem.level + 1) }]}
                                >
                                    <Text style={pdfStyles.listBullet}>{listItem.marker}</Text>
                                    <Text style={pdfStyles.listContent}>
                                        {renderInlineTokens(listItem.inlineTokens, `li-${index}-${li}`)}
                                    </Text>
                                </View>
                            ))}
                        </View>
                    );
                }

                case 'paragraph': {
                    if (!item.inlineTokens || item.inlineTokens.length === 0) {
                        return null;
                    }

                    return (
                        <Text
                            key={`para-${index}`}
                            style={pdfStyles.paragraph}
                        >
                            {renderInlineTokens(item.inlineTokens, `para-${index}`)}
                        </Text>
                    );
                }

                case 'table': {
                    return (
                        <View
                            key={`table-${index}`}
                            style={pdfStyles.table}
                        >
                            {item.rows?.map((row, rowIndex) => (
                                <View
                                    key={`row-${index}-${rowIndex}`}
                                    style={
                                        rowIndex === 0 ? pdfStyles.tableRow : [pdfStyles.tableRow, { marginTop: -1 }]
                                    }
                                    wrap={isTallRow(row, item.widths ?? [])}
                                >
                                    {row.map((cell, column) => (
                                        <Text
                                            key={`cell-${index}-${rowIndex}-${column}`}
                                            style={[
                                                pdfStyles.tableCell,
                                                ...(rowIndex === 0 ? [pdfStyles.tableHeader] : []),
                                                {
                                                    borderLeftWidth: column === 0 ? 0 : 1,
                                                    width: `${item.widths?.[column] ?? 0}%`,
                                                },
                                            ]}
                                        >
                                            {renderInlineTokens(cell, `cell-${index}-${rowIndex}-${column}`)}
                                        </Text>
                                    ))}
                                </View>
                            ))}
                        </View>
                    );
                }

                default: {
                    return null;
                }
            }
        })
        .flatMap((element, index) => {
            if (element === null) {
                return [];
            }

            const gap = index < parsed.length - 1 ? GAP_AFTER[parsed[index]?.type ?? ''] : undefined;

            return gap
                ? [
                      element,
                      <View
                          key={`gap-${index}`}
                          style={{ height: gap }}
                      />,
                  ]
                : [element];
        });

    return elements;
};

const DEFAULT_ACCENT = '#CE1126';
const ACCENT_RE = /^#?([\da-f]{6})$/i;

/** The branding every export of a report carries: its logo, the color of its headings and its footer. */
export type ReportBranding = Pick<ReportBrandingFragmentFragment, 'accent' | 'footer' | 'logo'>;

const resolveAccent = (branding: ReportBranding): string => {
    const digits = ACCENT_RE.exec(branding.accent)?.[1];

    return digits ? `#${digits}` : DEFAULT_ACCENT;
};

export function PDFReportDocument({ branding, content }: { branding?: ReportBranding; content: string }) {
    const elements = renderPDFContent(parseMarkdownTokens(content), branding && resolveAccent(branding));

    return (
        <Document>
            <Page
                size="A4"
                style={[pdfStyles.page, branding ? pdfStyles.pageWithFooter : pdfStyles.pageWithoutFooter]}
            >
                {branding?.logo && (
                    <Image
                        src={branding.logo}
                        style={pdfStyles.logo}
                    />
                )}
                {elements}
                {branding && (
                    <View
                        fixed
                        style={pdfStyles.footer}
                    >
                        <Text>{renderTextWithCJK(branding.footer, 'NotoSans', 'NotoSans', 'footer')}</Text>
                        <Text render={({ pageNumber, totalPages }) => `${pageNumber} / ${totalPages}`} />
                    </View>
                )}
            </Page>
        </Document>
    );
}

export const generatePDFFromMarkdownNew = async (
    content: string,
    fileName: string,
    branding?: ReportBranding,
): Promise<void> => {
    try {
        ensureFonts(`${content}${branding?.footer ?? ''}`);

        const blob = await pdf(
            <PDFReportDocument
                branding={branding}
                content={content}
            />,
        ).toBlob();

        const url = URL.createObjectURL(blob);
        const link = document.createElement('a');
        link.href = url;
        link.download = `${fileName}.pdf`;
        link.style.display = 'none';
        document.body.appendChild(link);
        link.click();
        link.remove();
        URL.revokeObjectURL(url);
    } catch (error) {
        Log.error('Failed to generate PDF:', error);
        throw error;
    }
};
