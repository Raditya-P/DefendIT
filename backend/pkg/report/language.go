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

	"Finding": "Temuan", "Affected": "Terdampak", "Property": "Properti", "Value": "Nilai", "CVSS vector": "Vektor CVSS",
	"Order": "Urutan", "Action": "Tindakan", "Activity": "Aktivitas", "Meaning": "Arti", "CVSS 3.1 score": "Skor CVSS 3.1",
	"Description": "Deskripsi", "Impact": "Dampak", "Remediation": "Remediasi", "Informational": "Informasional",

	"Open": "Terbuka", "Confirmed": "Terkonfirmasi", "Resolved": "Sudah diperbaiki",
	"Created": "Dibuat", "Running": "Berjalan", "Waiting": "Menunggu", "Finished": "Selesai", "Failed": "Gagal",

	"Exploitable now with severe consequences. Fix immediately.":                  "Bisa dieksploitasi sekarang dengan dampak sangat berat. Segera perbaiki.",
	"Exploitable with serious consequences. Fix as a priority.":                   "Bisa dieksploitasi dengan dampak serius. Prioritaskan perbaikannya.",
	"Exploitable under conditions, or with limited consequences. Schedule a fix.": "Bisa dieksploitasi dalam kondisi tertentu, atau dampaknya terbatas. Jadwalkan perbaikannya.",
	"Hard to exploit or of little consequence. Fix when convenient.":              "Sulit dieksploitasi atau dampaknya kecil. Perbaiki saat memungkinkan.",
	"No direct risk. Worth knowing.":                                              "Tidak ada risiko langsung. Perlu diketahui.",
}
