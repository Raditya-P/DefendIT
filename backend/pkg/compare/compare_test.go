package compare

import (
	"fmt"
	"slices"
	"testing"

	"defendit/pkg/database"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func finding(id int64, title, target, severity, status string) database.Finding {
	return database.Finding{
		ID: id, Title: title, Target: target,
		Severity: database.FindingSeverity(severity), Status: database.FindingStatus(status),
	}
}

func attackNode(id int64, kind, key, properties string) database.AttackNode {
	return database.AttackNode{ID: id, Kind: database.AttackNodeKind(kind), Key: key, Properties: []byte(properties)}
}

func findingIDs(findings []database.Finding) []int64 {
	ids := []int64{}
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	return ids
}

func nodeIDs(nodes []database.AttackNode) []int64 {
	ids := []int64{}
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	return ids
}

func TestCompare_Findings_SortsThemByWhatBecameOfThem(t *testing.T) {
	type outcome struct {
		isNew, notFound []int64
		changed         [][2]int64
		unchanged       int
	}
	for name, tc := range map[string]struct {
		earlier, later []database.Finding
		want           outcome
	}{
		"nothing recorded": {want: outcome{}},
		"only in the later flow": {
			later: []database.Finding{finding(11, "XSS", "shop", "high", "open")},
			want:  outcome{isNew: []int64{11}},
		},
		"only in the earlier flow": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "open")},
			want:    outcome{notFound: []int64{1}},
		},
		"the same title and target in another case": {
			earlier: []database.Finding{finding(1, "SQL Injection", "https://shop.example/A", "high", "open")},
			later:   []database.Finding{finding(11, "sql injection", "https://SHOP.example/a", "high", "open")},
			want:    outcome{unchanged: 1},
		},
		"the same title on another target": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "open")},
			later:   []database.Finding{finding(11, "XSS", "blog", "high", "open")},
			want:    outcome{isNew: []int64{11}, notFound: []int64{1}},
		},
		"another title on the same target": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "open")},
			later:   []database.Finding{finding(11, "Stored XSS", "shop", "high", "open")},
			want:    outcome{isNew: []int64{11}, notFound: []int64{1}},
		},
		"another severity": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "open")},
			later:   []database.Finding{finding(11, "XSS", "shop", "low", "open")},
			want:    outcome{changed: [][2]int64{{1, 11}}},
		},
		"another status": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "resolved")},
			later:   []database.Finding{finding(11, "XSS", "shop", "high", "confirmed")},
			want:    outcome{changed: [][2]int64{{1, 11}}},
		},
		"another description alone": {
			earlier: []database.Finding{{ID: 1, Title: "XSS", Description: "in the form"}},
			later:   []database.Finding{{ID: 11, Title: "XSS", Description: "in the search form"}},
			want:    outcome{unchanged: 1},
		},
		"a false positive that only one flow has": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "false_positive")},
			later:   []database.Finding{finding(11, "SSRF", "shop", "high", "false_positive")},
			want:    outcome{},
		},
		"a false positive in both flows": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "false_positive")},
			later:   []database.Finding{finding(11, "XSS", "shop", "low", "false_positive")},
			want:    outcome{},
		},
		"called a false positive since": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "open")},
			later:   []database.Finding{finding(11, "XSS", "shop", "high", "false_positive")},
			want:    outcome{changed: [][2]int64{{1, 11}}},
		},
		"confirmed after it was called a false positive": {
			earlier: []database.Finding{finding(1, "XSS", "shop", "high", "false_positive")},
			later:   []database.Finding{finding(11, "XSS", "shop", "high", "confirmed")},
			want:    outcome{changed: [][2]int64{{1, 11}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := Findings(tc.earlier, tc.later)

			assert.Equal(t, append([]int64{}, tc.want.isNew...), findingIDs(got.New))
			assert.Equal(t, append([]int64{}, tc.want.notFound...), findingIDs(got.NotFound))
			pairs := [][2]int64{}
			for _, change := range got.Changed {
				pairs = append(pairs, [2]int64{change.Before.ID, change.After.ID})
			}
			assert.Equal(t, append([][2]int64{}, tc.want.changed...), pairs)
			assert.Equal(t, len(tc.want.isNew), got.NewTotal)
			assert.Equal(t, len(tc.want.notFound), got.NotFoundTotal)
			assert.Equal(t, len(tc.want.changed), got.ChangedTotal)
			assert.Equal(t, tc.want.unchanged, got.UnchangedTotal)
		})
	}
}

func TestCompare_Findings_ListsTheFirst200AndCountsAll(t *testing.T) {
	var one, other, low, high []database.Finding
	for i := range int64(205) {
		one = append(one, finding(i, fmt.Sprintf("one %d", i), "shop", "high", "open"))
		other = append(other, finding(1000+i, fmt.Sprintf("other %d", i), "shop", "high", "open"))
		low = append(low, finding(2000+i, fmt.Sprintf("rated %d", i), "shop", "low", "open"))
		high = append(high, finding(3000+i, fmt.Sprintf("rated %d", i), "shop", "high", "open"))
	}

	got := Findings(slices.Concat(one, low), slices.Concat(other, high))

	require.Len(t, got.New, 200)
	require.Len(t, got.NotFound, 200)
	require.Len(t, got.Changed, 200)
	assert.Equal(t, int64(1000), got.New[0].ID)
	assert.Equal(t, int64(1199), got.New[199].ID)
	assert.Equal(t, []int{205, 205, 205}, []int{got.NewTotal, got.NotFoundTotal, got.ChangedTotal})
}

func TestCompare_Findings_LeavesItsInputAsItWas(t *testing.T) {
	earlier := []database.Finding{
		finding(1, "XSS", "shop", "high", "false_positive"), finding(2, "SSRF", "shop", "high", "open"),
	}

	Findings(earlier, nil)

	assert.Equal(t, []int64{1, 2}, findingIDs(earlier))
}

func TestCompare_Nodes_SortsThemByWhatBecameOfThem(t *testing.T) {
	type outcome struct {
		isNew, notFound []int64
		changed         map[int64][]PropertyChange
		unchanged       int
	}
	service := func(id int64, properties string) []database.AttackNode {
		return []database.AttackNode{attackNode(id, "service", "10.0.0.5:22/tcp", properties)}
	}
	for name, tc := range map[string]struct {
		earlier, later []database.AttackNode
		want           outcome
	}{
		"only in one flow": {
			earlier: []database.AttackNode{attackNode(1, "host", "10.0.0.5", `{}`)},
			later:   []database.AttackNode{attackNode(11, "host", "10.0.0.6", `{}`)},
			want:    outcome{isNew: []int64{11}, notFound: []int64{1}},
		},
		"the same key of another kind": {
			earlier: []database.AttackNode{attackNode(1, "port", "10.0.0.5:22/tcp", `{}`)},
			later:   []database.AttackNode{attackNode(11, "service", "10.0.0.5:22/tcp", `{}`)},
			want:    outcome{isNew: []int64{11}, notFound: []int64{1}},
		},
		"a port that is closed since": {
			earlier: []database.AttackNode{attackNode(1, "port", "10.0.0.5:22/tcp", `{"state":"open"}`)},
			later:   []database.AttackNode{attackNode(11, "port", "10.0.0.5:22/tcp", `{"state":"closed"}`)},
			want:    outcome{changed: map[int64][]PropertyChange{11: {{"state", "open", "closed"}}}},
		},
		"another service behind the port": {
			earlier: service(1, `{"name":"ssh","product":"OpenSSH","version":"9.2p1"}`),
			later:   service(11, `{"name":"http","product":"nginx","version":"1.27"}`),
			want: outcome{changed: map[int64][]PropertyChange{11: {
				{"name", "ssh", "http"}, {"product", "OpenSSH", "nginx"}, {"version", "9.2p1", "1.27"},
			}}},
		},
		"a version that only one flow looked for": {
			earlier: service(1, `{"product":"OpenSSH","version":"9.2p1"}`),
			later:   service(11, `{"product":"OpenSSH"}`),
			want:    outcome{unchanged: 1},
		},
		"a product in another case": {
			earlier: service(1, `{"product":"Nginx"}`),
			later:   service(11, `{"product":"nginx"}`),
			want:    outcome{unchanged: 1},
		},
		"a free property that agents word as they like": {
			earlier: []database.AttackNode{attackNode(1, "host", "10.0.0.5", `{"os":"Linux"}`)},
			later:   []database.AttackNode{attackNode(11, "host", "10.0.0.5", `{"os":"Debian 12"}`)},
			want:    outcome{unchanged: 1},
		},
		"what is not part of the infrastructure": {
			earlier: []database.AttackNode{
				attackNode(1, "vulnerability", "xss @ shop", `{}`), attackNode(2, "credential", "password:root@h", `{}`),
			},
			later: []database.AttackNode{
				attackNode(11, "attempt", "brute force", `{}`), attackNode(12, "access", "root@h", `{}`),
			},
			want: outcome{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Nodes(tc.earlier, tc.later)

			require.NoError(t, err)
			assert.Equal(t, append([]int64{}, tc.want.isNew...), nodeIDs(got.New))
			assert.Equal(t, append([]int64{}, tc.want.notFound...), nodeIDs(got.NotFound))
			require.Len(t, got.Changed, len(tc.want.changed))
			for _, change := range got.Changed {
				assert.Equal(t, tc.want.changed[change.Node.ID], change.Properties)
			}
			assert.Equal(t, len(tc.want.isNew), got.NewTotal)
			assert.Equal(t, len(tc.want.notFound), got.NotFoundTotal)
			assert.Equal(t, len(tc.want.changed), got.ChangedTotal)
			assert.Equal(t, tc.want.unchanged, got.UnchangedTotal)
		})
	}
}

func TestCompare_Nodes_ListsTheInfrastructureBeforeItsPages(t *testing.T) {
	got, err := Nodes(nil, []database.AttackNode{
		attackNode(1, "endpoint", "http://shop.example/", `{}`),
		attackNode(2, "web_app", "http://shop.example", `{}`),
		attackNode(3, "host", "shop.example", `{}`),
		attackNode(4, "service", "shop.example:80/tcp", `{}`),
		attackNode(5, "port", "shop.example:80/tcp", `{}`),
		attackNode(6, "host", "blog.example", `{}`),
	})

	require.NoError(t, err)
	assert.Equal(t, []int64{6, 3, 5, 4, 2, 1}, nodeIDs(got.New))
}

func TestCompare_Nodes_NamesTheNodeItCannotRead(t *testing.T) {
	good, bad := attackNode(1, "host", "h", `{}`), attackNode(7, "host", "h", `[]`)

	_, err := Nodes([]database.AttackNode{bad}, []database.AttackNode{good})
	require.ErrorContains(t, err, "attack node 7")
	_, err = Nodes([]database.AttackNode{good}, []database.AttackNode{bad})
	require.ErrorContains(t, err, "attack node 7")
}
