package recheck

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func page(body string, headers ...string) Response {
	response := Response{Status: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: body}
	for i := 0; i < len(headers); i += 2 {
		response.Header.Set(headers[i], headers[i+1])
	}
	return response
}

func redirect(status int, locations ...string) Response {
	return Response{Status: status, Header: http.Header{"Location": locations}}
}

func cut(response Response) Response {
	response.Truncated = true
	return response
}

func withStatus(status int, response Response) Response {
	response.Status = status
	return response
}

func TestRules_Judge_CountsOnlyASignTheBaselineDoesNotShow(t *testing.T) {
	const (
		passwd = "<pre>root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin</pre>"
		script = `<p>"'></script><script>rmark</script></p>`
		mysql  = "You have an error in your SQL syntax; check the manual"
	)
	plain := page("<p>Welcome</p>")

	for name, tc := range map[string]struct {
		check              Check
		baseline, response Response
		want               bool
		wantErr            string
	}{
		"redirect to the marker":                 {check: OpenRedirect, baseline: redirect(302, "/rmark"), response: redirect(302, "https://rmark.invalid/"), want: true},
		"redirect without a scheme":              {check: OpenRedirect, baseline: plain, response: redirect(307, "//rmark.invalid/"), want: true},
		"redirect with a backslash":              {check: OpenRedirect, baseline: plain, response: redirect(301, `/\rmark.invalid/`), want: true},
		"redirect with the target as user":       {check: OpenRedirect, baseline: plain, response: redirect(302, "https://10.0.0.5@rmark.invalid/"), want: true},
		"redirect that keeps it in the query":    {check: OpenRedirect, baseline: plain, response: redirect(302, "/login?next=https://rmark.invalid/")},
		"redirect that keeps it in the path":     {check: OpenRedirect, baseline: plain, response: redirect(302, "/https://rmark.invalid/")},
		"redirect under a trusted name":          {check: OpenRedirect, baseline: plain, response: redirect(302, "https://rmark.invalid.example.com/")},
		"a location that is not a redirect":      {check: OpenRedirect, baseline: plain, response: redirect(200, "https://rmark.invalid/")},
		"two locations":                          {check: OpenRedirect, baseline: plain, response: redirect(302, "https://rmark.invalid/", "/")},
		"the marker as a link on the page":       {check: OpenRedirect, baseline: plain, response: page(`<a href="https://rmark.invalid/">go</a>`)},
		"every value redirects there":            {check: OpenRedirect, baseline: redirect(302, "https://rmark.invalid/"), response: redirect(302, "https://rmark.invalid/")},
		"redirect with a page cut short":         {check: OpenRedirect, baseline: cut(plain), response: cut(redirect(302, "https://rmark.invalid/")), want: true},
		"no redirect with a page cut short":      {check: OpenRedirect, baseline: plain, response: cut(plain)},
		"script in the page":                     {check: ScriptInjection, baseline: plain, response: page(script), want: true},
		"script out of an attribute":             {check: ScriptInjection, baseline: plain, response: page(`<input value=""'></script><script>rmark</script>">`), want: true},
		"script out of a script":                 {check: ScriptInjection, baseline: plain, response: page(`<script>var q = ""'></script><script>rmark</script>";</script>`), want: true},
		"script on an error page":                {check: ScriptInjection, baseline: plain, response: withStatus(404, page(script)), want: true},
		"script escaped":                         {check: ScriptInjection, baseline: plain, response: page(`&#34;&#39;&gt;&lt;/script&gt;&lt;script&gt;rmark&lt;/script&gt;`)},
		"script with escaped brackets alone":     {check: ScriptInjection, baseline: plain, response: page(`"'>&lt;/script>&lt;script>rmark&lt;/script>`)},
		"script in a text field":                 {check: ScriptInjection, baseline: plain, response: page(`<textarea>` + script + `</textarea>`)},
		"script in a comment":                    {check: ScriptInjection, baseline: plain, response: page(`<!-- <script>rmark</script> -->`)},
		"script in a template":                   {check: ScriptInjection, baseline: plain, response: page(`<template>` + script + `</template>`)},
		"script in JSON":                         {check: ScriptInjection, baseline: plain, response: page(script, "Content-Type", "application/json")},
		"script in plain text":                   {check: ScriptInjection, baseline: plain, response: page(script, "Content-Type", "text/plain")},
		"script without a content type":          {check: ScriptInjection, baseline: plain, response: Response{Status: 200, Body: script}},
		"script in a download":                   {check: ScriptInjection, baseline: plain, response: page(script, "Content-Disposition", `attachment; filename="a.html"`)},
		"script in a redirect":                   {check: ScriptInjection, baseline: plain, response: withStatus(302, page(script))},
		"another script":                         {check: ScriptInjection, baseline: plain, response: page(`<script>rother</script><p>rmark</p>`)},
		"script under a policy":                  {check: ScriptInjection, baseline: plain, response: page(script, "Content-Security-Policy", "script-src 'self'"), wantErr: "Content-Security-Policy"},
		"no script under a policy":               {check: ScriptInjection, baseline: plain, response: page("rmark", "Content-Security-Policy", "script-src 'self'")},
		"script in a compressed page":            {check: ScriptInjection, baseline: plain, response: page("\x1f\x8b", "Content-Encoding", "gzip"), wantErr: "compressed"},
		"accounts of the system":                 {check: PathTraversal, baseline: plain, response: page(passwd), want: true},
		"accounts in escaped text":               {check: PathTraversal, baseline: plain, response: page("root:x:0:0:root:&#x2F;root:&#x2F;bin&#x2F;bash"), want: true},
		"win.ini":                                {check: PathTraversal, baseline: plain, response: page("; for 16-bit app support\n[fonts]\n[extensions]\n[mci extensions]\n"), want: true},
		"accounts on every page":                 {check: PathTraversal, baseline: page("Example: " + passwd), response: page(passwd)},
		"accounts on a page cut short":           {check: PathTraversal, baseline: cut(plain), response: page(passwd), wantErr: "longer than what is read"},
		"the path alone":                         {check: PathTraversal, baseline: plain, response: page("File ../../etc/passwd not found, ask root")},
		"half of win.ini":                        {check: PathTraversal, baseline: plain, response: page("[fonts]\nArial=1")},
		"no accounts before the cut":             {check: PathTraversal, baseline: plain, response: cut(plain), wantErr: "longer than what is read"},
		"accounts in a compressed page":          {check: PathTraversal, baseline: plain, response: page("", "Content-Encoding", "br"), wantErr: "compressed"},
		"accounts with an identity encoding":     {check: PathTraversal, baseline: plain, response: page(passwd, "Content-Encoding", "identity"), want: true},
		"MySQL error":                            {check: SQLError, baseline: plain, response: withStatus(500, page(mysql)), want: true},
		"PostgreSQL error, escaped":              {check: SQLError, baseline: plain, response: page(`ERROR: unterminated quoted string at or near &quot;&#39;&quot;`), want: true},
		"SQLite error":                           {check: SQLError, baseline: plain, response: page(`sqlite3.OperationalError: unrecognized token: "'1''"`), want: true},
		"SQL Server error":                       {check: SQLError, baseline: plain, response: page(`Unclosed quotation mark after the character string ''.`), want: true},
		"Oracle error":                           {check: SQLError, baseline: plain, response: page(`ORA-01756: quoted string not properly terminated`), want: true},
		"error on every page":                    {check: SQLError, baseline: page("Help: " + mysql), response: page(mysql)},
		"a failed conversion":                    {check: SQLError, baseline: plain, response: withStatus(500, page(`invalid input syntax for type integer: "1'"`))},
		"an error of another kind":               {check: SQLError, baseline: plain, response: withStatus(500, page("Internal Server Error"))},
		"a compressed error":                     {check: SQLError, baseline: plain, response: page("", "Content-Encoding", "gzip"), wantErr: "compressed"},
		"error against a compressed baseline":    {check: SQLError, baseline: page("", "Content-Encoding", "gzip"), response: page(mysql), wantErr: "compressed"},
		"error against a baseline cut too early": {check: SQLError, baseline: cut(plain), response: page(mysql), wantErr: "longer than what is read"},
	} {
		t.Run(name, func(t *testing.T) {
			plan, err := NewPlan(tc.check, "10.0.0.5", "http://10.0.0.5/", "q", "rmark")
			require.NoError(t, err)

			got, err := plan.Judge(plan.Probes[0], tc.baseline, tc.response)

			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
