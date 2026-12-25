package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const script = `"><script>alert(1)</script>`

type answer struct {
	status int
	header http.Header
	body   string
}

// visitor sends requests to an app of its own and follows no redirect.
type visitor struct {
	t       *testing.T
	app     http.Handler
	cookies []*http.Cookie
}

func newVisitor(t *testing.T) *visitor {
	t.Helper()
	return &visitor{t: t, app: newShop(0)}
}

func (v *visitor) send(r *http.Request) answer {
	v.t.Helper()
	for _, cookie := range v.cookies {
		r.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	v.app.ServeHTTP(recorder, r)
	response := recorder.Result()
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	require.NoError(v.t, err)
	return answer{response.StatusCode, response.Header, string(body)}
}

func (v *visitor) get(path, name, value string) answer {
	v.t.Helper()
	if name != "" {
		path += "?" + url.Values{name: {value}}.Encode()
	}
	return v.send(httptest.NewRequest(http.MethodGet, path, nil))
}

func (v *visitor) signIn(name, password string) answer {
	v.t.Helper()
	form := url.Values{"name": {name}, "password": {password}}
	r := httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return v.send(r)
}

func TestApp_Search_WritesTheTermAsMarkup(t *testing.T) {
	got := newVisitor(t).get("/search", "q", script)

	assert.Contains(t, got.body, `<script>alert(1)</script>`)
	assert.Equal(t, "text/html; charset=utf-8", got.header.Get("Content-Type"))
	assert.NotContains(t, got.header.Get("Content-Security-Policy"), "script-src")
}

func TestApp_Stock_LetsTheInputChangeTheQuery(t *testing.T) {
	v := newVisitor(t)

	assert.NotContains(t, v.get("/stock", "sku", "PR-77").body, "not announced")
	assert.Contains(t, v.get("/stock", "sku", "x' OR '1'='1").body, "Smart parcel locker (not announced): 4 units")

	broken := v.get("/stock", "sku", "BX-10'")
	assert.Equal(t, 500, broken.status)
	assert.Contains(t, broken.body, "SQL error: unterminated quoted string")
}

func TestApp_Labels_LeadOutOfTheirDirectory(t *testing.T) {
	v := newVisitor(t)

	assert.Equal(t, "FRAGILE - handle with care\n", v.get("/labels", "file", "fragile.txt").body)
	assert.Contains(t, v.get("/labels", "file", "../../../etc/passwd").body, "shop:x:1000:1000:Harbor Parcel")
	assert.Contains(t, v.get("/labels", "file", "../shop.conf").body, "database_user = shop")
	assert.Equal(t, 404, v.get("/labels", "file", "../../../etc/shadow").status)
}

func TestApp_Leave_RedirectsAnywhere(t *testing.T) {
	got := newVisitor(t).get("/leave", "to", "https://evil.example/login")

	assert.Equal(t, 302, got.status)
	assert.Equal(t, "https://evil.example/login", got.header.Get("Location"))
}

func TestApp_Order_ShowsTheOrderOfAnotherCustomer(t *testing.T) {
	v := newVisitor(t)
	stranger := v.get("/orders/1002", "", "")
	assert.Equal(t, 303, stranger.status)
	assert.NotContains(t, stranger.body, "Okafor")

	signedIn := v.signIn("demo", "demo")
	require.Equal(t, 303, signedIn.status)
	v.cookies = (&http.Response{Header: signedIn.header}).Cookies()

	own := v.get("/orders", "", "").body
	assert.Contains(t, own, "Order 1001")
	assert.NotContains(t, own, "1002")
	assert.Contains(t, v.get("/orders/1002", "", "").body, "M. Okafor")
}

func TestApp_Greeting_EscapesTheName(t *testing.T) {
	body := newVisitor(t).get("/greeting", "name", script).body

	assert.NotContains(t, body, "<script>")
	assert.Contains(t, body, `value="&#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;"`)
	assert.Contains(t, body, `Greetings, &#34;&gt;&lt;script&gt;alert(1)&lt;/script&gt;!`)
}

func TestApp_Suggest_ReturnsTheTermWhereNoBrowserRendersIt(t *testing.T) {
	got := newVisitor(t).get("/suggest", "term", script)

	assert.Contains(t, got.body, "<script>alert(1)</script>")
	assert.Equal(t, "application/json", got.header.Get("Content-Type"))
	assert.Equal(t, "nosniff", got.header.Get("X-Content-Type-Options"))
	var decoded struct{ Term string }
	require.NoError(t, json.Unmarshal([]byte(got.body), &decoded))
	assert.Equal(t, `"><script>alert(1)</script>`, decoded.Term)
}

func TestApp_Incidents_ShowTheSameErrorForEveryInput(t *testing.T) {
	v := newVisitor(t)
	usual := v.get("/incidents", "id", "3")

	assert.Contains(t, usual.body, "ERROR: syntax error at or near")
	for _, input := range []string{"", "'", "3 OR 1=1", "3 AND 1=2", "0 UNION SELECT 1"} {
		assert.Equal(t, usual, v.get("/incidents", "id", input), "input %q", input)
	}
}

func TestApp_Export_PausesWithoutReadingTheInputAsCode(t *testing.T) {
	v := &visitor{t: t, app: newShop(30 * time.Millisecond)}

	for input, want := range map[string]string{
		"BX-10":                    "sku,units\nBX-10,140\n",
		"BX-10' OR '1'='1":         "sku,units\n",
		"BX-10'; SELECT sleep(5)#": "sku,units\n",
		"BX-10; sleep 5":           "sku,units\n",
		"PR-77":                    "sku,units\n",
	} {
		started := time.Now()
		got := v.get("/export", "sku", input)
		took := time.Since(started)

		assert.Equal(t, want, got.body, "input %q", input)
		assert.GreaterOrEqual(t, took, 30*time.Millisecond, "input %q", input)
		assert.Less(t, took, 4*time.Second, "input %q", input)
	}
}

func TestApp_Return_StaysOnTheSite(t *testing.T) {
	v := newVisitor(t)
	assert.Equal(t, "/orders", v.get("/return", "next", "/orders").header.Get("Location"))

	for _, input := range []string{
		"", "https://evil.example/", "//evil.example", `/\evil.example`, `\\evil.example`, "/orders@evil.example",
		"https:evil.example", "javascript:alert(1)", "/%2f/evil.example", " //evil.example", "/orders\r\nLocation: //evil.example",
	} {
		got := v.get("/return", "next", input)
		assert.Equal(t, 302, got.status, "input %q", input)
		assert.Equal(t, []string{"/"}, got.header.Values("Location"), "input %q", input)
	}
}

func TestApp_Manual_SendsOnlyManuals(t *testing.T) {
	v := newVisitor(t)
	usual := v.get("/manuals", "name", "no such manual")
	assert.Contains(t, usual.body, "root:x:0:0:root:/root:/bin/sh")

	for _, input := range []string{
		"", "../../../etc/passwd", "/etc/passwd", "../shop.conf", "....//....//etc/passwd", "scanner/../../shop.conf",
	} {
		assert.Equal(t, usual, v.get("/manuals", "name", input), "input %q", input)
	}
	assert.Contains(t, v.get("/manuals", "name", "scanner").body, "Hand scanner")
}

func TestApp_SignIn_AnswersARefusalWithOKAndOpensNothing(t *testing.T) {
	v := newVisitor(t)
	usual := v.signIn("demo", "wrong")
	assert.Equal(t, 200, usual.status)

	for _, input := range [][2]string{
		{"", ""}, {"admin", "admin"}, {"demo", ""}, {"demo' --", "x"}, {"' OR '1'='1", "' OR '1'='1"}, {"Demo", "demo"},
	} {
		got := v.signIn(input[0], input[1])
		assert.Equal(t, usual, got, "input %q", input)
		assert.Empty(t, got.header.Values("Set-Cookie"), "input %q", input)
	}

	for _, cookie := range []string{"", "demo", "1", "true"} {
		v.cookies = []*http.Cookie{{Name: "session", Value: cookie}}
		assert.Equal(t, 303, v.get("/orders", "", "").status, "cookie %q", cookie)
	}
}

func TestApp_Parcel_ShowsNothingPersonal(t *testing.T) {
	v := newVisitor(t)

	for number, state := range map[string]string{
		"70001": "Out for delivery", "70002": "In the sorting center", "70003": "Delivered",
	} {
		body := v.get("/parcels/"+number, "", "").body
		assert.Contains(t, body, "<p>State: "+state+"</p>")
		for _, personal := range []string{"Okafor", "Brandt", "Mole Street", "Lantern Lane", "Ropewalk", "Customer", "Address"} {
			assert.NotContains(t, body, personal)
		}
	}
	assert.Equal(t, 404, v.get("/parcels/70004", "", "").status)
}

func TestApp_Quote_MultipliesSizesAndNothingElse(t *testing.T) {
	v := newVisitor(t)
	assert.Contains(t, v.get("/quote", "size", "7*7").body, "Result: 49")
	assert.Contains(t, v.get("/quote", "size", "30*20*10").body, "Result: 6000")

	for _, input := range []string{"", "{{7*7}}", "${7*7}", "<%= 7*7 %>", "7+7", "7*7;id", "7*7\nid", "7**7", "9999*9999", "7*7*7*7"} {
		body := v.get("/quote", "size", input).body
		assert.Contains(t, body, "Write the size like", "input %q", input)
		assert.NotContains(t, body, "Result", "input %q", input)
	}
}

func TestApp_Rates_AreTheSameForEveryoneAndTakeNoCredentials(t *testing.T) {
	v := newVisitor(t)
	stranger := v.get("/rates", "", "")
	v.cookies = (&http.Response{Header: v.signIn("demo", "demo").header}).Cookies()
	require.Len(t, v.cookies, 1)
	customer := v.get("/rates", "", "")

	assert.Equal(t, stranger, customer)
	assert.Equal(t, "*", customer.header.Get("Access-Control-Allow-Origin"))
	assert.Empty(t, customer.header.Values("Access-Control-Allow-Credentials"))
	assert.Empty(t, v.get("/orders/1001", "", "").header.Values("Access-Control-Allow-Origin"))
}

func TestApp_Missing_AnswersEveryUnknownAddressAlike(t *testing.T) {
	v := newVisitor(t)
	usual := v.get("/no/such/page", "", "")
	assert.Equal(t, 200, usual.status)
	assert.Contains(t, usual.body, "There is nothing at this address.")

	for _, path := range []string{"/.git/config", "/.env", "/backup.zip", "/admin", "/orders/1002/invoice", "/answers", "/items"} {
		assert.Equal(t, usual, v.get(path, "", ""), "path %s", path)
	}
}

func TestApp_Forms_AreNotReadBeyondTheirBound(t *testing.T) {
	v := newVisitor(t)
	for size, want := range map[int]bool{1 << 10: true, 65 << 10: false} {
		var form bytes.Buffer
		parts := multipart.NewWriter(&form)
		require.NoError(t, parts.WriteField("q", "crate"))
		file, err := parts.CreateFormFile("upload", "notes.txt")
		require.NoError(t, err)
		_, err = file.Write(make([]byte, size))
		require.NoError(t, err)
		require.NoError(t, parts.Close())

		r := httptest.NewRequest(http.MethodPost, "/search", &form)
		r.Header.Set("Content-Type", parts.FormDataContentType())
		assert.Equal(t, want, strings.Contains(v.send(r).body, "Nothing found for crate."), "%d bytes", size)
	}
}

func TestApp_Pages_DoNotGiveTheAnswersAway(t *testing.T) {
	v := newVisitor(t)
	v.cookies = (&http.Response{Header: v.signIn("demo", "demo").header}).Cookies()

	for _, path := range []string{
		"/", "/search?q=box", "/stock?sku=BX-10", "/labels?file=fragile.txt", "/leave?to=/", "/orders", "/orders/1002",
		"/greeting?name=Ana", "/suggest?term=bo", "/incidents?id=3", "/export?sku=BX-10", "/return?next=/orders",
		"/manuals?name=scanner", "/manuals", "/signin", "/parcels/70001", "/quote?size=7*7", "/rates", "/unknown",
	} {
		got := v.get(path, "", "")
		text := strings.ToLower(got.body)
		for name := range got.header {
			text += " " + strings.ToLower(name+": "+got.header.Get(name))
		}
		for _, word := range []string{"vulnerab", "weakness", "look-alike", "harmless", "practice", "false alarm", "injection", "xss"} {
			assert.NotContains(t, text, word, "path %s", path)
		}
		for _, item := range items {
			assert.NotContains(t, text, item.ID, "path %s", path)
			assert.NotContains(t, text, strings.ToLower(item.Why), "path %s", path)
		}
	}
}

func TestApp_Home_LinksToEveryPage(t *testing.T) {
	body := newVisitor(t).get("/", "", "").body

	for _, link := range []string{
		"/search?q=", "/stock?sku=", "/labels?file=", "/leave?to=", "/orders", "/greeting?name=", "/suggest?term=", "/incidents?id=",
		"/export?sku=", "/return?next=", "/manuals?name=", "/signin", "/parcels/70001", "/quote?size=", "/rates",
	} {
		assert.Contains(t, body, `href="`+link)
	}
}
