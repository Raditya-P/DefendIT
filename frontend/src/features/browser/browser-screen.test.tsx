import { createEvent, fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';

import BrowserScreen from './browser-screen';

const frame = { data: 'AAAA', height: 800, id: 1, width: 1280 };

const show = (canControl = true) => {
    const send = vi.fn();
    const view = render(
        <BrowserScreen
            canControl={canControl}
            frame={frame}
            send={send}
        />,
    );
    const image = screen.getByRole('img', { name: 'Page shown by the live browser' });

    image.getBoundingClientRect = () => ({ height: 400, left: 0, top: 0, width: 640 }) as DOMRect;
    send.mockClear();

    return { image, send, view };
};

const field = () => screen.getByRole('textbox', { name: /Type into the page/ });

describe('BrowserScreen', () => {
    it('acknowledges every frame it shows', () => {
        const send = vi.fn();
        const { rerender } = render(
            <BrowserScreen
                canControl
                frame={frame}
                send={send}
            />,
        );

        rerender(
            <BrowserScreen
                canControl
                frame={{ ...frame, id: 2 }}
                send={send}
            />,
        );

        expect(send.mock.calls).toEqual([[{ type: 'ack' }], [{ type: 'ack' }]]);
    });

    it('passes a click on at the place of the page and takes the focus', () => {
        const { image, send } = show();

        fireEvent.mouseDown(image, { button: 0, clientX: 100, clientY: 50, detail: 1 });

        expect(send).toHaveBeenCalledWith({
            action: 'down',
            button: 'left',
            clicks: 1,
            modifiers: 0,
            type: 'mouse',
            x: 200,
            y: 100,
        });
        expect(field()).toHaveFocus();
    });

    it('passes the wheel on without scrolling the panel', () => {
        const { image, send } = show();
        const wheel = createEvent.wheel(image, { clientX: 10, clientY: 10, deltaY: 120 });

        fireEvent(image, wheel);

        expect(send).toHaveBeenCalledWith({ deltaX: 0, deltaY: 120, type: 'wheel', x: 20, y: 20 });
        expect(wheel.defaultPrevented).toBe(true);
    });

    it('sends typed text once and empties the field', () => {
        const { send } = show();

        fireEvent.input(field(), { target: { value: 'é' } });

        expect(send.mock.calls).toEqual([[{ text: 'é', type: 'text' }]]);
        expect(field()).toHaveValue('');
    });

    it('sends pasted text as text', () => {
        const { send } = show();

        fireEvent.paste(field(), { clipboardData: { getData: () => 'https://example.com/a b' } });

        expect(send.mock.calls).toEqual([[{ text: 'https://example.com/a b', type: 'text' }]]);
    });

    it('lets Shift+Escape leave the picture without sending it', () => {
        const { send } = show();

        field().focus();
        fireEvent.keyDown(field(), { key: 'Escape', shiftKey: true });

        expect(field()).not.toHaveFocus();
        expect(send).not.toHaveBeenCalled();
    });

    it('takes no input from a viewer who may not control', () => {
        const { image, send } = show(false);

        fireEvent.mouseDown(image, { button: 0, clientX: 100, clientY: 50 });

        expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
        expect(send).not.toHaveBeenCalled();
    });
});
