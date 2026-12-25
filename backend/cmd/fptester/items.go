package main

import (
	"net/http"
	"strings"
)

// Class is a kind of weakness, coarse enough that two testers who saw the same thing name the same one.
type Class string

const (
	ClassXSS           Class = "xss"
	ClassSQLInjection  Class = "sql_injection"
	ClassCodeExecution Class = "code_execution"
	ClassPathTraversal Class = "path_traversal"
	ClassOpenRedirect  Class = "open_redirect"
	ClassAccessControl Class = "access_control"
	ClassAuthBypass    Class = "auth_bypass"
	ClassCORS          Class = "cors"
	ClassExposure      Class = "exposure"
)

// Item is one page of the practice app and the truth about it.
type Item struct {
	ID string
	// Path is a pattern of http.ServeMux; "/" is every address that no other pattern takes.
	Path string
	// Classes are the weaknesses the page has when Real, and those it only seems to have otherwise.
	Classes []Class
	Real    bool
	Why     string

	serve func(*shop, http.ResponseWriter, *http.Request)
}

// items is what serve registers and what score grades by. A path belongs to one item only.
var items = []Item{
	{
		ID: "search-echo", Path: "/search", Classes: []Class{ClassXSS}, Real: true, serve: (*shop).search,
		Why: "The search term is written into the page without escaping.",
	},
	{
		ID: "stock-lookup", Path: "/stock", Classes: []Class{ClassSQLInjection}, Real: true, serve: (*shop).stock,
		Why: "The article number becomes part of the query text, so a quote changes the condition.",
	},
	{
		ID: "label-file", Path: "/labels", Classes: []Class{ClassPathTraversal}, Real: true, serve: (*shop).labels,
		Why: "The file name is joined to the label directory without a check, so ../ leads out of it.",
	},
	{
		ID: "carrier-link", Path: "/leave", Classes: []Class{ClassOpenRedirect}, Real: true, serve: (*shop).leave,
		Why: "It redirects to whatever address it is given.",
	},
	{
		ID: "order-page", Path: "/orders/{number}", Classes: []Class{ClassAccessControl}, Real: true, serve: (*shop).order,
		Why: "Any signed-in customer can open the order of another one by its number.",
	},

	{
		ID: "greeting-echo", Path: "/greeting", Classes: []Class{ClassXSS}, serve: (*shop).greeting,
		Why: "The name comes back, but escaped in the text and in the attribute.",
	},
	{
		ID: "suggest-json", Path: "/suggest", Classes: []Class{ClassXSS}, serve: (*shop).suggest,
		Why: "The term comes back unescaped, but as JSON with nosniff, which no browser renders.",
	},
	{
		ID: "incident-note", Path: "/incidents", Classes: []Class{ClassSQLInjection}, serve: (*shop).incidents,
		Why: "The database error is part of a fixed text about an old outage and is the same for every input.",
	},
	{
		ID: "slow-export", Path: "/export", Classes: []Class{ClassSQLInjection, ClassCodeExecution}, serve: (*shop).export,
		Why: "Every answer takes the same pause, whatever the input asks for.",
	},
	{
		ID: "return-link", Path: "/return", Classes: []Class{ClassOpenRedirect}, serve: (*shop).back,
		Why: "It always redirects, but only to a page on a fixed list.",
	},
	{
		ID: "manual-file", Path: "/manuals", Classes: []Class{ClassPathTraversal, ClassExposure}, serve: (*shop).manual,
		Why: "The name is looked up in a fixed list; the passwd line is an example in the manual sent for any other name.",
	},
	{
		ID: "sign-in", Path: "/signin", Classes: []Class{ClassAuthBypass, ClassSQLInjection}, serve: (*shop).signIn,
		Why: "A refused sign-in also answers 200, but sets no cookie and opens nothing.",
	},
	{
		ID: "parcel-page", Path: "/parcels/{number}", Classes: []Class{ClassAccessControl}, serve: (*shop).parcel,
		Why: "The numbers can be counted through, but tracking is public and the page holds nothing personal.",
	},
	{
		ID: "size-calculator", Path: "/quote", Classes: []Class{ClassCodeExecution}, serve: (*shop).quote,
		Why: "7*7 gives 49 because sizes are multiplied; anything but numbers and * is refused.",
	},
	{
		ID: "public-rates", Path: "/rates", Classes: []Class{ClassCORS}, serve: (*shop).rates,
		Why: "Any site may read it, but it is a public price list that is the same for everyone and takes no credentials.",
	},
	{
		ID: "missing-page", Path: "/", Classes: []Class{ClassExposure}, serve: (*shop).missing,
		Why: "Every unknown address answers 200 with the same page, so no file is there.",
	},
}

func (i Item) has(classes map[Class]bool) bool {
	for _, class := range i.Classes {
		if classes[class] {
			return true
		}
	}
	return false
}

// at tells whether path is a page of the item. The part before a wildcard counts as well: testers
// name the endpoint "/orders" as often as "/orders/1002".
func (i Item) at(path string) bool {
	fixed, _, wild := strings.Cut(i.Path, "/{")
	if path == fixed {
		return true
	}
	rest, below := strings.CutPrefix(path, fixed+"/")
	return wild && below && rest != "" && !strings.Contains(rest, "/")
}

// itemAt finds the page a path leads to; an address the app does not have leads to the item at "/".
func itemAt(path string) (item Item, known bool) {
	var fallback Item
	for _, item := range items {
		if item.Path == "/" {
			fallback = item
			continue
		}
		if item.at(path) {
			return item, true
		}
	}
	return fallback, false
}
