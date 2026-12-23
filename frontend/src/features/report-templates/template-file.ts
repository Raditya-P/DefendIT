/** The same bound the server puts on an imported file. */
export const TEMPLATE_FILE_LIMIT = 1024 * 1024;

const slug = (name: string): string =>
    name
        .toLowerCase()
        .replaceAll(/[^\p{L}\p{N}]+/gu, '-')
        .replaceAll(/^-+|-+$/g, '') || 'report-template';

export function downloadTemplateFile(name: string, content: string): void {
    const url = URL.createObjectURL(new Blob([content], { type: 'application/json' }));
    const link = document.createElement('a');

    link.href = url;
    link.download = `${slug(name)}.json`;
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
}
