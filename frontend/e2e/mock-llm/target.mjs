// The site the tests of the live browser open. It listens beside the mock model on a port of its own,
// because the model's address is one the live browser refuses.
import { URLSearchParams } from 'node:url';

const page = (title, body) => `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>${title}</title>
<style>body{margin:0;font:16px sans-serif}input{position:fixed;inset:0;width:100%;height:100%;font-size:48px}</style>
</head><body>${body}</body></html>`;

export const respondTarget = (request, response) => {
    let form = '';

    request.on('data', (chunk) => {
        form += chunk;
    });
    request.on('end', () => {
        const signedIn = request.method === 'POST' && new URLSearchParams(form).get('password') === 'E2e-Secret-41!';

        response.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
        response.end(
            signedIn
                ? page('E2E signed in', '<h1>Welcome back</h1>')
                : page(
                      'E2E sign in',
                      `<h1>E2E_TARGET_PAGE</h1><form method="post" action="/">
<input type="password" name="password" aria-label="Password" autofocus></form>`,
                  ),
        );
    });
};
