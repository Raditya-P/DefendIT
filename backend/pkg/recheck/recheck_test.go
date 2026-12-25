package recheck

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecheck_NewPlan_BuildsTheRequestsOfEachCheck(t *testing.T) {
	for check, want := range map[Check]struct {
		baseline string
		probes   []string
	}{
		OpenRedirect: {
			baseline: "http://10.0.0.5:8080/go?lang=id&next=%2Frmark",
			probes: []string{
				"http://10.0.0.5:8080/go?lang=id&next=https%3A%2F%2Frmark.invalid%2F",
				"http://10.0.0.5:8080/go?lang=id&next=%2F%2Frmark.invalid%2F",
			},
		},
		ScriptInjection: {
			baseline: "http://10.0.0.5:8080/go?lang=id&next=rmark",
			probes: []string{
				"http://10.0.0.5:8080/go?lang=id&next=%22%27%3E%3C%2Fscript%3E%3Cscript%3Ermark%3C%2Fscript%3E",
			},
		},
		PathTraversal: {
			baseline: "http://10.0.0.5:8080/go?lang=id&next=" + tenUp + "rmark",
			probes: []string{
				"http://10.0.0.5:8080/go?lang=id&next=" + tenUp + "etc%2Fpasswd",
				"http://10.0.0.5:8080/go?lang=id&next=%2Fetc%2Fpasswd",
				"http://10.0.0.5:8080/go?lang=id&next=" + tenUp + "windows%2Fwin.ini",
			},
		},
		SQLError: {
			baseline: "http://10.0.0.5:8080/go?lang=id&next=home",
			probes:   []string{"http://10.0.0.5:8080/go?lang=id&next=home%27"},
		},
	} {
		t.Run(string(check), func(t *testing.T) {
			plan, err := NewPlan(check, "10.0.0.5:8080", "http://10.0.0.5:8080/go?next=home&lang=id#top", "next", "rmark")

			require.NoError(t, err)
			assert.Equal(t, want.baseline, plan.Baseline)
			assert.Equal(t, want.probes, plan.Probes)
			assert.NotEmpty(t, plan.Proof())
		})
	}
}

const tenUp = "..%2F..%2F..%2F..%2F..%2F..%2F..%2F..%2F..%2F..%2F"

func TestRecheck_NewPlan_ReplacesAValueThatIsNotPlain(t *testing.T) {
	for name, address := range map[string]string{
		"a payload in the address": "http://10.0.0.5/item?id=7'%20OR%201=1--",
		"no such parameter":        "http://10.0.0.5/item",
		"the parameter twice":      "http://10.0.0.5/item?id=%3Cb%3E&id=You+have+an+error+in+your+SQL+syntax",
	} {
		t.Run(name, func(t *testing.T) {
			plan, err := NewPlan(SQLError, "10.0.0.5", address, "id", "rmark")

			require.NoError(t, err)
			assert.Equal(t, "http://10.0.0.5/item?id=1", plan.Baseline)
			assert.Equal(t, []string{"http://10.0.0.5/item?id=1%27"}, plan.Probes)
		})
	}
}

func TestRecheck_NewPlan_StaysOnTheTargetOfTheFinding(t *testing.T) {
	const offTarget = "not on the target of the finding"
	for name, tc := range map[string]struct {
		target, address string
		wantErr         string
	}{
		"the same page":                       {target: "https://shop.example.com/search?q=x", address: "https://shop.example.com/search"},
		"a page under it":                     {target: "https://shop.example.com/app/", address: "https://shop.example.com/app/item"},
		"a target with a remark":              {target: "http://10.0.0.5:8080, the admin panel", address: "http://10.0.0.5:8080/x"},
		"host and port with a protocol":       {target: "10.0.0.5:8080/tcp", address: "http://10.0.0.5:8080/x"},
		"another spelling of the host":        {target: "Shop.Example.com.", address: "https://SHOP.example.com/"},
		"the default port written out":        {target: "https://shop.example.com:443", address: "https://shop.example.com/"},
		"an IPv6 address":                     {target: "fd00::5", address: "http://[fd00:0::5]/"},
		"another host":                        {target: "https://shop.example.com", address: "https://evil.example.com/", wantErr: offTarget},
		"another port":                        {target: "10.0.0.5:8080", address: "http://10.0.0.5:8081/", wantErr: offTarget},
		"a port the bare host does not name":  {target: "10.0.0.5", address: "http://10.0.0.5:6379/", wantErr: offTarget},
		"the port of the other scheme":        {target: "https://shop.example.com", address: "http://shop.example.com/", wantErr: offTarget},
		"another service without a port":      {target: "ssh://10.0.0.5", address: "http://10.0.0.5/", wantErr: offTarget},
		"another page":                        {target: "https://shop.example.com/search", address: "https://shop.example.com/searches", wantErr: offTarget},
		"another page through dots":           {target: "https://shop.example.com/app", address: "https://shop.example.com/app/../admin", wantErr: offTarget},
		"a component instead of an address":   {target: "Search form", address: "http://10.0.0.5/", wantErr: offTarget},
		"no target":                           {target: " ", address: "http://10.0.0.5/", wantErr: offTarget},
		"the target as a user name":           {target: "10.0.0.5", address: "http://10.0.0.5@evil.example.com/", wantErr: "user name"},
		"a backslash before another host":     {target: "10.0.0.5", address: `http://10.0.0.5\@evil.example.com/`, wantErr: "full http or https address"},
		"an address that is no web address":   {target: "10.0.0.5", address: "file:///etc/passwd", wantErr: "full http or https address"},
		"a zone that could carry other words": {target: "fe80::1", address: "http://[fe80::1%25eth0;id]/", wantErr: "no valid host"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewPlan(SQLError, tc.target, tc.address, "id", "rmark")

			if tc.wantErr != "" {
				assert.ErrorContains(t, err, tc.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestRecheck_NewPlan_RefusesWhatItCannotTest(t *testing.T) {
	for name, tc := range map[string]struct {
		check              Check
		address, parameter string
		wantErr            string
	}{
		"an unknown check": {check: "rce", address: "http://10.0.0.5/", parameter: "id", wantErr: `"rce" is none of the checks`},
		"no parameter":     {check: SQLError, address: "http://10.0.0.5/", wantErr: "parameter must name one parameter"},
		"a broken query":   {check: SQLError, address: "http://10.0.0.5/?a=%zz", parameter: "id", wantErr: "query of url cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewPlan(tc.check, "10.0.0.5", tc.address, tc.parameter, "rmark")

			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestRecheck_NewToken_IsAnotherWordEachTime(t *testing.T) {
	first, second := NewToken(), NewToken()

	assert.NotEqual(t, first, second)
	assert.Regexp(t, regexp.MustCompile(`^r[0-9a-f]{24}$`), first)
}
