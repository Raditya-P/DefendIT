import { useEffect, useState } from 'react';

import { t } from '@/lib/i18n';

import { describeContent, type FileContent, imageType, VIEW_LIMIT } from './artifacts-utils';

type FileState = { content: FileContent; url?: string } | { error: string };

/** Reads the beginning of a file, or all of an image, from its download address. */
export function useFileContent(href: string, name: string): FileState | undefined {
    const [state, setState] = useState<null | { href: string; value: FileState }>(null);

    useEffect(() => {
        const controller = new AbortController();
        let url: string | undefined;

        const read = async () => {
            const response = await fetch(href, { credentials: 'include', signal: controller.signal });

            if (!response.ok || !response.body) {
                throw new Error(t('The file could not be read ({status})', { status: response.status }));
            }

            const type = imageType(name);

            if (type) {
                url = URL.createObjectURL(new Blob([await response.arrayBuffer()], { type }));
                setState({ href, value: { content: { kind: 'image', type }, url } });

                return;
            }

            const reader = response.body.getReader();
            const chunks: Uint8Array<ArrayBuffer>[] = [];
            let size = 0;

            while (size <= VIEW_LIMIT) {
                const { done, value } = await reader.read();

                if (done) {
                    break;
                }

                chunks.push(value);
                size += value.length;
            }

            void reader.cancel();

            const bytes = new Uint8Array(await new Blob(chunks).arrayBuffer());

            setState({
                href,
                value: { content: describeContent(bytes.subarray(0, VIEW_LIMIT), size > VIEW_LIMIT) },
            });
        };

        read().catch((error: unknown) => {
            if (!controller.signal.aborted) {
                setState({
                    href,
                    value: { error: error instanceof Error ? error.message : t('The file could not be read') },
                });
            }
        });

        return () => {
            controller.abort();

            if (url) {
                URL.revokeObjectURL(url);
            }
        };
    }, [href, name]);

    return state?.href === href ? state.value : undefined;
}
