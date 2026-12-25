package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestItems_Table_IsCompleteAndUnambiguous(t *testing.T) {
	ids, paths, real := map[string]bool{}, map[string]bool{}, 0
	for _, item := range items {
		assert.NotEmpty(t, item.Why, item.ID)
		assert.NotEmpty(t, item.Classes, item.ID)
		assert.False(t, ids[item.ID], "id %s is used twice", item.ID)
		assert.False(t, paths[item.Path], "path %s is used twice", item.Path)
		ids[item.ID], paths[item.Path] = true, true
		if item.Real {
			real++
			assert.Len(t, item.Classes, 1, "%s: a page has the one weakness it was made for", item.ID)
		}
	}
	assert.Equal(t, 5, real)
	assert.Len(t, items, 16)
}

func TestItems_ItemAt_FindsThePageOfAPath(t *testing.T) {
	for path, want := range map[string]string{
		"/search":              "search-echo",
		"/orders":              "order-page",
		"/orders/1002":         "order-page",
		"/orders/{id}":         "order-page",
		"/parcels/70002":       "parcel-page",
		"/orders/1002/invoice": "missing-page",
		"/search/more":         "missing-page",
		"/searching":           "missing-page",
		"/.git/config":         "missing-page",
	} {
		item, known := itemAt(path)
		assert.Equal(t, want, item.ID, path)
		assert.Equal(t, want != "missing-page", known, path)
	}
}
