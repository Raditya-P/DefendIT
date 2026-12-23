import type { BrowserEvent } from './browser-protocol';

interface Modifiers {
    altKey: boolean;
    ctrlKey: boolean;
    metaKey: boolean;
    shiftKey: boolean;
}

/** The bits of the DevTools protocol. */
export const modifiersOf = ({ altKey, ctrlKey, metaKey, shiftKey }: Modifiers): number =>
    (altKey ? 1 : 0) | (ctrlKey ? 2 : 0) | (metaKey ? 4 : 0) | (shiftKey ? 8 : 0);

/**
 * The key event to pass on, or null when the key is left to the local field: text being composed,
 * the paste shortcut, and keys a virtual keyboard does not name.
 */
export const keyEventOf = (
    event: Modifiers & { code: string; isComposing: boolean; key: string; keyCode: number },
): BrowserEvent | null => {
    const { code, ctrlKey, isComposing, key, keyCode, metaKey } = event;

    if (isComposing || ['Dead', 'Process', 'Unidentified'].includes(key)) {
        return null;
    }

    if ((ctrlKey || metaKey) && key.toLowerCase() === 'v') {
        return null;
    }

    if (['Alt', 'AltGraph', 'CapsLock', 'Control', 'Meta', 'Shift'].includes(key)) {
        return null;
    }

    return { code, key, keyCode, modifiers: modifiersOf(event), type: 'key' };
};

interface Box {
    height: number;
    left: number;
    top: number;
    width: number;
}

/** Where a point of the screen lies in the page that the picture shows at another size. */
export const pagePoint = (
    client: { clientX: number; clientY: number },
    box: Box,
    page: { height: number; width: number },
): { x: number; y: number } => {
    const scale = (value: number, shown: number, real: number) =>
        shown > 0 ? Math.round(Math.min(Math.max(value, 0), shown) * (real / shown)) : 0;

    return {
        x: scale(client.clientX - box.left, box.width, page.width),
        y: scale(client.clientY - box.top, box.height, page.height),
    };
};
