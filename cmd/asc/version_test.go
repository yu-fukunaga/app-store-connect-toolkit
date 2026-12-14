package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersionCommandPrintsBuildVersion(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"version"}, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSpace(out.String())
	if got == "" || got != buildVersion() {
		t.Fatalf("version printed %q, build info says %q", got, buildVersion())
	}
}

func TestMCPRejectsStrayArguments(t *testing.T) {
	var out, errOut strings.Builder
	if err := run([]string{"mcp", "dev"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), `"dev"`) {
		t.Fatalf("err = %v", err)
	}
}
