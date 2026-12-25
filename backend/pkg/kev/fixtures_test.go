package kev

import (
	"fmt"
	"strings"
)

func row(cve, added, due, ransomware string) string {
	return fmt.Sprintf(`{"cveID":%q,"vendorProject":"Example","dateAdded":%q,"dueDate":%q,"knownRansomwareCampaignUse":%q}`, cve, added, due, ransomware)
}

func feedOf(released string, count int, rows ...string) string {
	return fmt.Sprintf(`{"title":"Catalog","catalogVersion":"test","dateReleased":%q,"count":%d,"vulnerabilities":[%s]}`,
		released, count, strings.Join(rows, ","))
}

// numbered returns count rows, CVE-2020-1000 and up.
func numbered(count int) []string {
	rows := make([]string, count)
	for i := range rows {
		rows[i] = row(fmt.Sprintf("CVE-2020-%d", 1000+i), "2020-05-01", "2020-05-15", "Unknown")
	}
	return rows
}
