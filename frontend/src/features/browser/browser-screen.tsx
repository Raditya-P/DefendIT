import type { ClipboardEvent, FormEvent, KeyboardEvent, MouseEvent, TouchEvent } from 'react';

import { useEffect, useRef } from 'react';

import { t } from '@/lib/i18n';

import type { BrowserEvent, BrowserFrame } from './browser-protocol';

import { keyEventOf, modifiersOf, pagePoint } from './browser-input';

const MOVE_INTERVAL = 60;
const BUTTONS = ['left', 'middle', 'right'] as const;

interface BrowserScreenProps {
    canControl: boolean;
    frame: BrowserFrame;
    send: (event: BrowserEvent) => void;
}

/** The live picture of the shown tab; what is done on it is done in the page. */
function BrowserScreen({ canControl, frame, send }: BrowserScreenProps) {
    const imageRef = useRef<HTMLImageElement>(null);
    const fieldRef = useRef<HTMLTextAreaElement>(null);
    const lastMoveRef = useRef(0);
    const touchRef = useRef<null | { x: number; y: number }>(null);
    const frameRef = useRef(frame);

    useEffect(() => {
        frameRef.current = frame;
        // The server sends on only after this, so a slow viewer falls behind instead of queuing.
        send({ type: 'ack' });
    }, [frame, send]);

    useEffect(() => {
        const image = imageRef.current;

        if (!image || !canControl) {
            return;
        }

        // React registers wheel listeners as passive, and the panel must not scroll with the page.
        const handleWheel = (event: WheelEvent) => {
            event.preventDefault();
            const point = pagePoint(event, image.getBoundingClientRect(), frameRef.current);

            send({ ...point, deltaX: event.deltaX, deltaY: event.deltaY, type: 'wheel' });
        };

        image.addEventListener('wheel', handleWheel, { passive: false });

        return () => image.removeEventListener('wheel', handleWheel);
    }, [canControl, send]);

    const handleMouse = (event: MouseEvent<HTMLImageElement>) => {
        const action = event.type === 'mousedown' ? 'down' : event.type === 'mouseup' ? 'up' : 'move';

        if (!canControl) {
            return;
        }

        event.preventDefault();

        if (action === 'move') {
            if (event.timeStamp - lastMoveRef.current < MOVE_INTERVAL) {
                return;
            }

            lastMoveRef.current = event.timeStamp;
        } else {
            fieldRef.current?.focus({ preventScroll: true });
        }

        const isHeld = action !== 'move' || event.buttons > 0;

        send({
            ...pagePoint(event, event.currentTarget.getBoundingClientRect(), frame),
            action,
            button: isHeld ? BUTTONS[event.button] : undefined,
            clicks: action === 'move' ? undefined : event.detail,
            modifiers: modifiersOf(event),
            type: 'mouse',
        });
    };

    const handleTouchStart = (event: TouchEvent) => {
        const touch = event.touches[0];

        touchRef.current = touch ? { x: touch.clientX, y: touch.clientY } : null;
    };

    const handleTouchMove = (event: TouchEvent<HTMLImageElement>) => {
        const touch = event.touches[0];
        const previous = touchRef.current;

        if (!canControl || !touch || !previous) {
            return;
        }

        touchRef.current = { x: touch.clientX, y: touch.clientY };
        send({
            ...pagePoint(touch, event.currentTarget.getBoundingClientRect(), frame),
            deltaX: previous.x - touch.clientX,
            deltaY: previous.y - touch.clientY,
            type: 'wheel',
        });
    };

    const handleKey = (event: KeyboardEvent<HTMLTextAreaElement>) => {
        // Every other key goes to the page, so this one is the way out for a keyboard user.
        if (event.key === 'Escape' && event.shiftKey) {
            event.currentTarget.blur();

            return;
        }

        const passed = keyEventOf({
            altKey: event.altKey,
            code: event.code,
            ctrlKey: event.ctrlKey,
            isComposing: event.nativeEvent.isComposing,
            key: event.key,
            keyCode: event.keyCode,
            metaKey: event.metaKey,
            shiftKey: event.shiftKey,
        });

        if (passed) {
            event.preventDefault();
            send(passed);
        }
    };

    const sendTyped = (field: HTMLTextAreaElement) => {
        if (field.value) {
            send({ text: field.value, type: 'text' });
            field.value = '';
        }
    };

    const handleInput = (event: FormEvent<HTMLTextAreaElement>) => {
        if (!(event.nativeEvent as InputEvent).isComposing) {
            sendTyped(event.currentTarget);
        }
    };

    const handlePaste = (event: ClipboardEvent) => {
        event.preventDefault();
        const text = event.clipboardData.getData('text');

        if (text) {
            send({ text, type: 'text' });
        }
    };

    return (
        <div className="focus-within:ring-ring relative w-fit max-w-full overflow-hidden rounded-md border focus-within:ring-2">
            <img
                alt={t('Page shown by the live browser')}
                className="block h-auto max-w-full touch-none select-none"
                draggable={false}
                height={frame.height}
                onContextMenu={(event) => canControl && event.preventDefault()}
                onMouseDown={handleMouse}
                onMouseMove={handleMouse}
                onMouseUp={handleMouse}
                onTouchMove={handleTouchMove}
                onTouchStart={handleTouchStart}
                ref={imageRef}
                src={`data:image/jpeg;base64,${frame.data}`}
                width={frame.width}
            />
            {canControl && (
                <textarea
                    aria-label={t('Type into the page. Shift+Escape leaves it.')}
                    autoCapitalize="off"
                    autoComplete="off"
                    autoCorrect="off"
                    className="pointer-events-none absolute top-0 left-0 size-px resize-none opacity-0"
                    onCompositionEnd={(event) => sendTyped(event.currentTarget)}
                    onInput={handleInput}
                    onKeyDown={handleKey}
                    onPaste={handlePaste}
                    ref={fieldRef}
                    spellCheck={false}
                />
            )}
        </div>
    );
}

export default BrowserScreen;
