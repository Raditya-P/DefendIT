package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"defendit/pkg/report"

	"github.com/stretchr/testify/require"
)

func save(t *testing.T, name string, content []byte) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(file, content, 0o600))
	return file
}

func saveFindings(t *testing.T, findings []report.Finding) string {
	t.Helper()
	data, err := json.Marshal(findings)
	require.NoError(t, err)
	return save(t, "findings.json", data)
}
