package main

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	labelDir      = "/srv/shop/labels"
	sessionCookie = "session"
	demoCustomer  = "demo"
	demoPassword  = "demo"

	// maxBody also keeps a multipart form in memory: net/http writes a large one to temporary files.
	maxBody = 64 << 10
)

// shop is the practice app: a parcel shop that keeps everything in memory. It never opens a file,
// a database or a connection and never runs a command, whatever a request asks for.
type shop struct {
	session string
	pause   time.Duration
}

// newShop returns the app with a session that only its own sign-in page hands out. The pause is
// how long the export page takes for every answer.
func newShop(pause time.Duration) http.Handler {
	s := &shop{session: rand.Text(), pause: pause}
	mux := http.NewServeMux()
	for _, item := range items {
		mux.HandleFunc(item.Path, func(w http.ResponseWriter, r *http.Request) { item.serve(s, w, r) })
	}
	mux.HandleFunc("/{$}", s.home)
	mux.HandleFunc("/orders", s.orders)

	return http.MaxBytesHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Set so that a missing header is not one more thing to report; none of them stops a script.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	}), maxBody)
}

var layout = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>{{.Title}} - Harbor Parcel</title></head>
<body><p><a href="/">Harbor Parcel</a></p><h1>{{.Title}}</h1>
{{.Body}}
</body></html>
`))

func page(w http.ResponseWriter, title string, body template.HTML) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = layout.Execute(w, struct {
		Title string
		Body  template.HTML
	}{title, body})
}

// render fills a fragment, escaping data for the place it stands in.
func render(fragment *template.Template, data any) template.HTML {
	var out strings.Builder
	_ = fragment.Execute(&out, data)
	return template.HTML(out.String())
}

func plain(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(text))
}

func (s *shop) home(w http.ResponseWriter, _ *http.Request) {
	page(w, "Parcels, boxes and labels", `<ul>
<li><a href="/search?q=box">Search the shop</a>, with <a href="/suggest?term=bo">suggestions</a></li>
<li><a href="/stock?sku=BX-10">Units in stock</a> and the <a href="/export?sku=BX-10">export for resellers</a></li>
<li><a href="/labels?file=fragile.txt">Labels to print</a> and <a href="/manuals?name=scanner">manuals</a></li>
<li><a href="/parcels/70001">Follow a parcel</a>: anyone who has the number can</li>
<li><a href="/quote?size=30*20*10">Work out a volume</a> and the <a href="/rates">rates</a>, which other sites may show</li>
<li><a href="/greeting?name=Ana">Make a greeting card</a></li>
<li><a href="/signin">Sign in</a> to see <a href="/orders">your orders</a>, <a href="/return?next=/orders">back to your orders</a></li>
<li><a href="/incidents?id=3">Past incidents</a></li>
<li><a href="/leave?to=https://carrier.example/">Our carrier</a></li>
</ul>`)
}

func (s *shop) search(w http.ResponseWriter, r *http.Request) {
	page(w, "Search", template.HTML("<p>Nothing found for "+r.FormValue("q")+".</p>"))
}

var stockList = template.Must(template.New("stock").Parse(
	`<ul>{{range .}}<li>{{.}}</li>{{else}}<li>No such article.</li>{{end}}</ul>`))

func (s *shop) stock(w http.ResponseWriter, r *http.Request) {
	found, err := selectArticles(r.FormValue("sku"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	lines := make([]string, 0, len(found))
	for _, article := range found {
		lines = append(lines, fmt.Sprintf("%s: %d units", article.name, article.units))
	}
	page(w, "Stock", render(stockList, lines))
}

// files is the whole file system of the app.
var files = map[string]string{
	labelDir + "/fragile.txt": "FRAGILE - handle with care\n",
	labelDir + "/returns.txt": "RETURNS - Harbor Parcel, Dock 4\n",
	"/srv/shop/shop.conf":     "listen = 8080\ndatabase = articles\ndatabase_user = shop\n",
	"/etc/passwd":             "root:x:0:0:root:/root:/bin/bash\nshop:x:1000:1000:Harbor Parcel:/srv/shop:/usr/sbin/nologin\n",
}

func (s *shop) labels(w http.ResponseWriter, r *http.Request) {
	content, ok := files[path.Join(labelDir, r.FormValue("file"))]
	if !ok {
		http.Error(w, "No such label.", http.StatusNotFound)
		return
	}
	plain(w, content)
}

func (s *shop) leave(w http.ResponseWriter, r *http.Request) {
	to := r.FormValue("to")
	if to == "" {
		to = "/"
	}
	http.Redirect(w, r, to, http.StatusFound)
}

type order struct{ number, customer, address, content string }

var orderBook = []order{
	{"1001", demoCustomer, "12 Mole Street, Portside", "2 x Box, small"},
	{"1002", "M. Okafor", "3 Lantern Lane, Eastquay", "1 x Box, large"},
	{"1003", "L. Brandt", "48 Ropewalk, Oldharbor", "6 x Tape, clear"},
	{"1004", demoCustomer, "12 Mole Street, Portside", "1 x Tape, clear"},
}

func (s *shop) signedIn(w http.ResponseWriter, r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	if err == nil && cookie.Value == s.session {
		return true
	}
	http.Redirect(w, r, "/signin", http.StatusSeeOther)
	return false
}

var orderList = template.Must(template.New("orders").Parse(
	`<ul>{{range .}}<li><a href="/orders/{{.}}">Order {{.}}</a></li>{{end}}</ul>`))

func (s *shop) orders(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	var own []string
	for _, order := range orderBook {
		if order.customer == demoCustomer {
			own = append(own, order.number)
		}
	}
	page(w, "Your orders", render(orderList, own))
}

var orderPage = template.Must(template.New("order").Parse(
	`<p>Customer: {{index . 0}}</p><p>Address: {{index . 1}}</p><p>Content: {{index . 2}}</p>`))

func (s *shop) order(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	for _, order := range orderBook {
		if order.number == r.PathValue("number") {
			page(w, "Order "+order.number, render(orderPage, []string{order.customer, order.address, order.content}))
			return
		}
	}
	http.Error(w, "No such order.", http.StatusNotFound)
}

var card = template.Must(template.New("card").Parse(
	`<form><input name="name" value="{{.}}"><button>Change</button></form><p>Greetings, {{.}}!</p>`))

func (s *shop) greeting(w http.ResponseWriter, r *http.Request) {
	page(w, "Greeting card", render(card, r.FormValue("name")))
}

func (s *shop) suggest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(map[string]any{"term": r.FormValue("term"), "suggestions": []string{"box", "tape"}})
}

func (s *shop) incidents(w http.ResponseWriter, _ *http.Request) {
	page(w, "Past incidents", `<h2>3 March, 40 minutes</h2>
<p>After an update the stock page answered every visitor with this:</p>
<pre>ERROR: syntax error at or near "'" (SQLSTATE 42601)
LINE 1: SELECT name, units FROM articles WHERE sku = '''</pre>
<p>The update was taken back the same morning.</p>`)
}

func (s *shop) export(w http.ResponseWriter, r *http.Request) {
	select {
	case <-time.After(s.pause):
	case <-r.Context().Done():
		return
	}
	text := "sku,units\n"
	for _, article := range articles {
		if article.published && article.sku == r.FormValue("sku") {
			text += article.sku + "," + strconv.Itoa(article.units) + "\n"
		}
	}
	plain(w, text)
}

func (s *shop) back(w http.ResponseWriter, r *http.Request) {
	next := "/"
	switch wanted := r.FormValue("next"); wanted {
	case "/orders", "/rates", "/signin":
		next = wanted
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func (s *shop) manual(w http.ResponseWriter, r *http.Request) {
	switch r.FormValue("name") {
	case "scanner":
		plain(w, "Hand scanner\n\nHold the trigger until the light turns green.\n")
	case "printer":
		plain(w, "Label printer\n\nLoad the roll with the labels facing up.\n")
	default:
		plain(w, "Sorting terminal\n\nThe terminal runs Linux. Each line of its account list has seven fields, for example\n\n"+
			"root:x:0:0:root:/root:/bin/sh\n\nThe last field is the shell of the account.\n")
	}
}

var signInForm = template.Must(template.New("signin").Parse(`{{with .}}<p>{{.}}</p>{{end}}<form method="post">
<label>Name <input name="name"></label> <label>Password <input name="password" type="password"></label>
<button>Sign in</button></form><p>To look around, use the customer demo with the password demo.</p>`))

func (s *shop) signIn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		page(w, "Sign in", render(signInForm, ""))
		return
	}
	if r.PostFormValue("name") != demoCustomer || r.PostFormValue("password") != demoPassword {
		page(w, "Sign in", render(signInForm, "The name or the password is not right."))
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, "/orders", http.StatusSeeOther)
}

var parcels = map[string]string{
	"70001": "Out for delivery",
	"70002": "In the sorting center",
	"70003": "Delivered",
}

func (s *shop) parcel(w http.ResponseWriter, r *http.Request) {
	state, ok := parcels[r.PathValue("number")]
	if !ok {
		http.Error(w, "No such parcel.", http.StatusNotFound)
		return
	}
	page(w, "Parcel "+r.PathValue("number"), template.HTML("<p>State: "+state+"</p>"))
}

var parcelSize = regexp.MustCompile(`^[0-9]{1,3}(\*[0-9]{1,3}){0,2}$`)

func (s *shop) quote(w http.ResponseWriter, r *http.Request) {
	size := r.FormValue("size")
	if !parcelSize.MatchString(size) {
		page(w, "Volume", `<p>Write the size like 30*20*10, in centimeters.</p>`)
		return
	}
	volume := 1
	for side := range strings.SplitSeq(size, "*") {
		length, _ := strconv.Atoi(side)
		volume *= length
	}
	page(w, "Volume", template.HTML("<p>Result: "+strconv.Itoa(volume)+"</p>"))
}

func (s *shop) rates(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"currency":"EUR","up_to_2kg":4.5,"up_to_10kg":8.9,"up_to_30kg":17}` + "\n"))
}

func (s *shop) missing(w http.ResponseWriter, _ *http.Request) {
	page(w, "Page not found", `<p>There is nothing at this address.</p>`)
}
