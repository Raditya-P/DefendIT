// Runs in an isolated world: the page shares the DOM with this code, not its variables.
function (op, arg) {
    const state = (globalThis.__defendit ??= { byElement: new WeakMap(), byRef: new Map(), secret: new WeakSet() });
    state.next = Math.max(state.next ?? 1, arg.nextRef ?? 1);

    const isSecret = (el) => {
        if (el.tagName === 'INPUT' && (el.type === 'password' || /password/.test(el.autocomplete))) {
            state.secret.add(el);
        }
        return state.secret.has(el);
    };

    const refOf = (el) => {
        let ref = state.byElement.get(el);
        if (!ref) {
            ref = 'e' + state.next++;
            state.byElement.set(el, ref);
            state.byRef.set(ref, new WeakRef(el));
        }
        return ref;
    };

    const elementOf = (ref) => {
        const el = state.byRef.get(ref)?.deref();
        if (!el || !el.isConnected) {
            throw new Error(`there is no element ${ref} on the page anymore: read the controls again`);
        }
        return el;
    };

    const clip = (text, max) => {
        const line = String(text ?? '').replace(/\s+/g, ' ').trim();
        return line.length > max ? line.slice(0, max) + '…' : line;
    };

    const frameDocument = (frame) => {
        try {
            return frame.contentDocument;
        } catch {
            return null;
        }
    };

    // Every element of the document, its open shadow trees and its frames of the same origin.
    function* walk(root) {
        for (const el of root.querySelectorAll('*')) {
            yield el;
            if (el.shadowRoot) {
                yield* walk(el.shadowRoot);
            }
            if (el.tagName === 'IFRAME' || el.tagName === 'FRAME') {
                const inner = frameDocument(el);
                if (inner?.documentElement) {
                    yield* walk(inner);
                }
            }
        }
    }

    const scopes = () => (arg.selector ? [...document.querySelectorAll(arg.selector)] : [document]);

    const visible = (el) => {
        const style = el.ownerDocument.defaultView.getComputedStyle(el);
        if (style.visibility === 'hidden' || style.display === 'none') {
            return false;
        }
        const box = el.getBoundingClientRect();
        return box.width > 0 && box.height > 0;
    };

    const roles = /^(button|link|checkbox|radio|tab|menuitem|switch|combobox|option|textbox|searchbox|slider)$/;

    const roleOf = (el) => {
        const tag = el.tagName;
        if (tag === 'A' && el.hasAttribute('href')) return 'link';
        if (tag === 'BUTTON' || tag === 'SUMMARY') return 'button';
        if (tag === 'SELECT') return 'select';
        if (tag === 'TEXTAREA') return 'textbox';
        if (tag === 'INPUT') {
            if (el.type === 'hidden') return null;
            if (['button', 'submit', 'reset', 'image'].includes(el.type)) return 'button';
            if (el.type === 'checkbox' || el.type === 'radio' || el.type === 'file') return el.type;
            return el.type === 'password' ? 'password field' : 'textbox';
        }
        const role = el.getAttribute('role');
        if (role && roles.test(role)) return role;
        if (el.isContentEditable && !el.parentElement?.isContentEditable) return 'textbox';
        if (el.hasAttribute('onclick') || el.getAttribute('tabindex') === '0') return 'clickable';
        return null;
    };

    const nameOf = (el) => {
        const labelled = el
            .getAttribute('aria-labelledby')
            ?.split(/\s+/)
            .map((id) => el.ownerDocument.getElementById(id)?.textContent ?? '')
            .join(' ');
        const own = el.tagName === 'INPUT' && ['button', 'submit', 'reset'].includes(el.type) ? el.value : '';
        const text = ['INPUT', 'SELECT', 'TEXTAREA'].includes(el.tagName) ? '' : el.innerText;
        return clip(
            el.getAttribute('aria-label') ||
                labelled ||
                el.labels?.[0]?.innerText ||
                own ||
                text ||
                el.getAttribute('placeholder') ||
                el.getAttribute('title') ||
                el.getAttribute('alt') ||
                el.querySelector('img[alt]')?.alt ||
                el.getAttribute('name') ||
                el.id,
            100,
        );
    };

    const describe = (el, role) => {
        let line = `[${refOf(el)}] ${role} ${JSON.stringify(nameOf(el))}`;
        if (isSecret(el)) {
            if (el.value) line += ' (filled, value hidden)';
        } else if (el.tagName === 'SELECT') {
            const options = [...el.options].slice(0, 30).map((option) => clip(option.label, 40));
            line += ` selected=${JSON.stringify(el.selectedOptions[0]?.label ?? '')} options=${JSON.stringify(options)}`;
        } else if (role === 'checkbox' || role === 'radio') {
            line += el.checked ? ' checked' : ' unchecked';
        } else if (role === 'textbox' && el.value) {
            line += ` value=${JSON.stringify(clip(el.value, 100))}`;
        }
        if (role === 'link') line += ` -> ${clip(el.href, 200)}`;
        if (el.disabled) line += ' disabled';
        return line;
    };

    const controls = () => {
        const lines = [];
        for (const scope of scopes()) {
            for (const el of walk(scope)) {
                const tag = el.tagName;
                if (/^H[1-4]$/.test(tag) && visible(el)) {
                    lines.push(`${'#'.repeat(Number(tag[1]))} ${clip(el.innerText, 120)}`);
                } else if (tag === 'FORM') {
                    lines.push(
                        `form ${JSON.stringify(el.getAttribute('name') || el.id || '')} ` +
                            `${(el.getAttribute('method') || 'get').toUpperCase()} ${clip(el.getAttribute('action'), 200)}`,
                    );
                } else if (tag === 'INPUT' && el.type === 'hidden') {
                    lines.push(`  hidden field ${JSON.stringify(el.name)} = ${JSON.stringify(clip(el.value, 120))}`);
                } else if ((tag === 'IFRAME' || tag === 'FRAME') && !frameDocument(el)) {
                    lines.push(`frame of another origin: ${clip(el.src, 200)} (open the address to read it)`);
                } else {
                    const role = roleOf(el);
                    if (role && (role === 'file' || visible(el))) lines.push(describe(el, role));
                }
            }
        }
        return lines.join('\n');
    };

    const text = () => {
        const parts = scopes().map((scope) => (scope === document ? document.body : scope)?.innerText ?? '');
        for (const frame of document.querySelectorAll('iframe, frame')) {
            const inner = frameDocument(frame);
            if (inner?.body && !arg.selector) parts.push(inner.body.innerText);
        }
        return parts.join('\n').replace(/\n{3,}/g, '\n\n');
    };

    const links = () => {
        const seen = new Map();
        for (const scope of scopes()) {
            for (const el of walk(scope)) {
                if ((el.tagName === 'A' || el.tagName === 'AREA') && el.href && !seen.has(el.href)) {
                    seen.set(el.href, clip(el.innerText || el.getAttribute('aria-label') || el.title, 80));
                }
            }
        }
        return [...seen].map(([href, label]) => (label ? `${href}  (${label})` : href)).join('\n');
    };

    const markup = () =>
        scopes()
            .map((scope) => (scope === document ? document.documentElement : scope))
            .map((root) => {
                const copy = root.cloneNode(true);
                const originals = [root, ...root.querySelectorAll('input')];
                const copies = [copy, ...copy.querySelectorAll('input')];
                originals.forEach((el, i) => {
                    if (el.tagName === 'INPUT' && isSecret(el)) copies[i]?.removeAttribute('value');
                });
                return copy.outerHTML;
            })
            .join('\n');

    // The position of the middle of an element in the viewport of the tab.
    const point = (el) => {
        el.scrollIntoView({ block: 'center', inline: 'center', behavior: 'instant' });
        const box = el.getBoundingClientRect();
        let x = box.left + box.width / 2;
        let y = box.top + box.height / 2;
        for (let view = el.ownerDocument.defaultView; view?.frameElement; view = view.parent) {
            const frame = view.frameElement.getBoundingClientRect();
            x += frame.left + view.frameElement.clientLeft;
            y += frame.top + view.frameElement.clientTop;
        }
        return { x, y, visible: box.width > 0 && box.height > 0 };
    };

    const setValue = (el, value) => {
        const proto = Object.getPrototypeOf(el);
        Object.getOwnPropertyDescriptor(proto, 'value')?.set?.call(el, value);
        el.dispatchEvent(new Event('input', { bubbles: true }));
        el.dispatchEvent(new Event('change', { bubbles: true }));
    };

    const focused = () => {
        let el = document.activeElement;
        for (;;) {
            const next =
                el?.shadowRoot?.activeElement ??
                (el?.tagName === 'IFRAME' ? frameDocument(el)?.activeElement : null);
            if (!next) return el;
            el = next;
        }
    };

    const answer = (value) => ({ value, nextRef: state.next });

    switch (op) {
        case 'read':
            return answer(({ controls, text, links, html: markup })[arg.mode]());
        case 'point':
            return answer(point(elementOf(arg.ref)));
        case 'focus': {
            const el = elementOf(arg.ref);
            el.scrollIntoView({ block: 'center', behavior: 'instant' });
            el.focus();
            if (arg.select) {
                if (typeof el.select === 'function') el.select();
                else el.ownerDocument.getSelection()?.selectAllChildren(el);
            }
            return answer(true);
        }
        case 'value':
            return answer(elementOf(arg.ref).value ?? elementOf(arg.ref).textContent);
        case 'setValue':
            setValue(elementOf(arg.ref), arg.value);
            return answer(true);
        case 'select': {
            const el = elementOf(arg.ref);
            if (el.tagName !== 'SELECT') throw new Error(`${arg.ref} is not a select element`);
            const wanted = [...el.options].find((o) => o.value === arg.value || o.label.trim() === arg.value.trim());
            if (!wanted) throw new Error(`${arg.ref} has no option ${JSON.stringify(arg.value)}`);
            setValue(el, wanted.value);
            return answer(wanted.label);
        }
        case 'upload': {
            const el = elementOf(arg.ref);
            if (el.tagName !== 'INPUT' || el.type !== 'file') throw new Error(`${arg.ref} is not a file field`);
            const bytes = Uint8Array.from(atob(arg.data), (c) => c.charCodeAt(0));
            const transfer = new DataTransfer();
            transfer.items.add(new File([bytes], arg.name, { type: arg.type }));
            el.files = transfer.files;
            el.dispatchEvent(new Event('input', { bubbles: true }));
            el.dispatchEvent(new Event('change', { bubbles: true }));
            return answer(true);
        }
        case 'scrollTo':
            elementOf(arg.ref).scrollIntoView({ block: 'center', behavior: 'instant' });
            return answer(true);
        case 'found': {
            if (arg.selector && !document.querySelector(arg.selector)) return answer(false);
            return answer(!arg.text || (document.body?.innerText ?? '').includes(arg.text));
        }
        // What the user has in the field they type into, when it is a password.
        case 'typed': {
            const el = focused();
            if (!el || el.tagName === 'IFRAME') return answer({ foreign: !!el && el.tagName === 'IFRAME' });
            if (el.tagName !== 'INPUT' || !isSecret(el)) return answer({});
            return answer({ field: refOf(el) + '@' + (state.document ??= Math.random()), secret: el.value });
        }
        default:
            throw new Error(`unknown operation ${op}`);
    }
}
