package report

import (
	"testing"

	"defendit/pkg/kev"

	"github.com/stretchr/testify/assert"
)

func TestLanguage_Markdown_WritesTheFixedTextsInTheLanguageOfTheReport(t *testing.T) {
	in := engagement(TemplateClient)
	in.Language = "Bahasa Indonesia"
	in.Findings[1].KnownExploited = []kev.Entry{{CVE: "CVE-2021-44228", Added: "2021-12-10", Ransomware: true}}

	got := Markdown(in)

	assert.Equal(t, []string{
		"# Assessment of shop.example.com",
		"## Ringkasan Eksekutif",
		"## Ruang Lingkup dan Pendekatan",
		"## Hasil Sekilas",
		"## Temuan",
		"### 1. SQL injection in | search",
		"#### Deskripsi", "##### Overview", "###### Detail", "#### Dampak", "#### Proof of Concept", "#### Remediasi",
		"### 2. Outdated TLS",
		"#### Deskripsi", "#### Remediasi",
		"### 3. Directory listing on /static",
		"#### Deskripsi", "#### Remediasi",
		"## Yang Belum Diuji",
		"## Rekomendasi",
		"## Lampiran A. Skala Severity",
		"## Lampiran B. Pekerjaan yang Dilakukan",
	}, headings(got))
	assert.Contains(t, got, "**Disiapkan untuk:** Example Ltd  \n**Disiapkan oleh:** Acme Security  \n**Tanggal:** 5 Maret 2026")
	assert.Contains(t, got, "| Critical | High | Medium | Low | Informasional | Total |")
	assert.Contains(t, got, "| # | Temuan | Severity | Terdampak | Status |")
	assert.Contains(t, got, "| 2 | Outdated TLS | Critical (9.1) | 10.0.0.5:443 | Sudah diperbaiki |")
	assert.Contains(t, got, "| 1.2 | Try injections | Gagal |\n| 2 | Write up | Menunggu |\n| 2.1 | Collect evidence | Dibuat |")
	assert.Contains(t, got, "Host, port, layanan, dan halaman yang tercatat: 6, terdiri dari 3 dengan temuan, 1 dengan catatan pengujian tanpa temuan, dan 2 tanpa catatan pengujian.")
	assert.Contains(t, got, "| Layanan | 10.0.0.5:22/tcp | ssh, OpenSSH 9.2p1 |")
	assert.Contains(t, got, "| Vektor CVSS | CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:H/A:H |")
	assert.Contains(t, got, "| Diketahui dieksploitasi | Ya: CVE-2021-44228 tercantum di CISA sejak 2021-12-10, dipakai dalam serangan ransomware |")
	assert.Contains(t, got, "| High | 7.0 - 8.9 | Bisa dieksploitasi dengan dampak serius. Prioritaskan perbaikannya. |")
}

func TestLanguage_Markdown_TranslatesTheBlocksAndTheContentsOfAnOwnTemplate(t *testing.T) {
	in := engagement(TemplateClient)
	in.Language = "id"
	in.Layout = Layout{Cover: "{{date}}", Sections: []Section{
		{ID: "contents", Type: SectionGenerated, Block: BlockContents},
		{ID: "list", Type: SectionGenerated, Block: BlockFindingList},
		{ID: "plan", Type: SectionGenerated, Block: BlockRemediationPlan},
		{ID: "own", Type: SectionText, Title: "House rules", Body: "Ask first."},
	}}

	got := Markdown(in)

	assert.Equal(t, []string{"# 5 Maret 2026", "## Daftar Isi", "## Semua Temuan", "## Rencana Remediasi", "## House rules"}, headings(got))
	assert.Contains(t, got, "- Semua Temuan\n- Rencana Remediasi\n- House rules\n")
	assert.Contains(t, got, "| Urutan | Temuan | Severity | Tindakan |")
}

func TestLanguage_Markdown_SaysThatThereAreNoFindings(t *testing.T) {
	in := engagement(TemplateExecutive)
	in.Findings = nil
	in.Language = "Indonesian"

	assert.Contains(t, Markdown(in), "Tidak ada temuan yang tercatat selama pengujian ini.")
}

func TestLanguage_Markdown_StaysEnglishForALanguageWithoutOwnTexts(t *testing.T) {
	in := engagement(TemplateClient)
	in.Language = "German"

	got := Markdown(in)

	assert.Contains(t, got, "## Executive Summary")
	assert.Contains(t, got, "**Date:** 5 March 2026")
}
