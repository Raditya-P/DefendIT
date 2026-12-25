package report

import (
	"fmt"
	"strings"
	"time"
)

// lexicon translates the fixed texts of a report. A text it does not hold stays as it is, so the
// nil lexicon is English.
type lexicon map[string]string

func (l lexicon) text(english string) string {
	if translated, ok := l[english]; ok {
		return translated
	}
	return english
}

func (l lexicon) texts(english ...string) []string {
	translated := make([]string, len(english))
	for i, text := range english {
		translated[i] = l.text(text)
	}
	return translated
}

func (l lexicon) date(at time.Time) string {
	return fmt.Sprintf("%d %s %d", at.Day(), l.text(at.Month().String()), at.Year())
}

// lexiconOf finds the lexicon by the language of a report, which is a name that a user typed or
// a model chose.
func lexiconOf(language string) lexicon {
	language = strings.ToLower(strings.TrimSpace(language))
	if language == "id" || language == "id-id" || strings.Contains(language, "indonesia") {
		return indonesian
	}
	return nil
}

var indonesian = lexicon{
	"January": "Januari", "February": "Februari", "March": "Maret", "May": "Mei", "June": "Juni", "July": "Juli",
	"August": "Agustus", "October": "Oktober", "December": "Desember",

	"Prepared for:": "Disiapkan untuk:",
	"Prepared by:":  "Disiapkan oleh:",
	"Date:":         "Tanggal:",

	"Contents":                   "Daftar Isi",
	"Results at a Glance":        "Hasil Sekilas",
	"All Findings":               "Semua Temuan",
	"Findings":                   "Temuan",
	"Remediation Plan":           "Rencana Remediasi",
	"Appendix A. Severity Scale": "Lampiran A. Skala Severity",
	"Appendix B. Work Performed": "Lampiran B. Pekerjaan yang Dilakukan",
	"Appendix C. Evidence":       "Lampiran C. Bukti",
	"Executive Summary":          "Ringkasan Eksekutif",
	"Scope and Approach":         "Ruang Lingkup dan Pendekatan",
	"Recommendations":            "Rekomendasi",
	"Technical Summary":          "Ringkasan Teknis",
	"Attack Narrative":           "Narasi Serangan",
	"Summary for Leadership":     "Ringkasan untuk Pimpinan",
	"Business Risk":              "Risiko Bisnis",
	"Priorities":                 "Prioritas",
	"No findings were recorded during this engagement.": "Tidak ada temuan yang tercatat selama pengujian ini.",

	"What Was Not Tested": "Yang Belum Diuji",
	"No hosts, ports, services or pages were recorded, so there is nothing to measure what was tested against.":                                           "Tidak ada host, port, layanan, atau halaman yang tercatat, sehingga tidak ada acuan untuk mengukur apa yang sudah diuji.",
	"Hosts, ports, services and pages on record: %d, of which %d with a finding, %d with a recorded test but no finding, and %d with no recorded test.":   "Host, port, layanan, dan halaman yang tercatat: %d, terdiri dari %d dengan temuan, %d dengan catatan pengujian tanpa temuan, dan %d tanpa catatan pengujian.",
	"\"No recorded test\" does not mean safe or vulnerable: the record holds nothing that tested the item. Whatever was never discovered is not counted.": "\"Tanpa catatan pengujian\" tidak berarti aman atau rentan: tidak ada catatan bahwa item itu pernah diuji. Apa pun yang tidak pernah ditemukan tidak ikut dihitung.",
	"Noted but not confirmed: %s":                   "Tercatat tetapi belum terkonfirmasi: %s",
	"Not listed here: %d more.":                     "Tidak dicantumkan di sini: %d lagi.",
	"Planned work that failed or was not finished:": "Pekerjaan terencana yang gagal atau belum selesai:",
	"No recorded test":                              "Tanpa catatan pengujian", "Type": "Jenis", "Details": "Detail", "Service": "Layanan", "Web application": "Aplikasi web",

	"Finding": "Temuan", "Affected": "Terdampak", "Property": "Properti", "Value": "Nilai", "CVSS vector": "Vektor CVSS",
	"Order": "Urutan", "Action": "Tindakan", "Activity": "Aktivitas", "Meaning": "Arti", "CVSS 3.1 score": "Skor CVSS 3.1",
	"Description": "Deskripsi", "Impact": "Dampak", "Remediation": "Remediasi", "Informational": "Informasional",

	"Known exploited": "Diketahui dieksploitasi", "Yes": "Ya", "%s listed by CISA since %s": "%s tercantum di CISA sejak %s",
	"used in ransomware attacks": "dipakai dalam serangan ransomware",

	"Open": "Terbuka", "Confirmed": "Terkonfirmasi", "Resolved": "Sudah diperbaiki",
	"Created": "Dibuat", "Running": "Berjalan", "Waiting": "Menunggu", "Finished": "Selesai", "Failed": "Gagal",

	"Exploitable now with severe consequences. Fix immediately.":                  "Bisa dieksploitasi sekarang dengan dampak sangat berat. Segera perbaiki.",
	"Exploitable with serious consequences. Fix as a priority.":                   "Bisa dieksploitasi dengan dampak serius. Prioritaskan perbaikannya.",
	"Exploitable under conditions, or with limited consequences. Schedule a fix.": "Bisa dieksploitasi dalam kondisi tertentu, atau dampaknya terbatas. Jadwalkan perbaikannya.",
	"Hard to exploit or of little consequence. Fix when convenient.":              "Sulit dieksploitasi atau dampaknya kecil. Perbaiki saat memungkinkan.",
	"No direct risk. Worth knowing.":                                              "Tidak ada risiko langsung. Perlu diketahui.",
}
