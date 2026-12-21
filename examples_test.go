package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type expectation struct {
	Stage  string `json:"stage"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Status int    `json:"status"`
}

func loadExpectations(t *testing.T) map[string]expectation {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("examples", "expectations.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expectations map[string]expectation
	if err := json.Unmarshal(data, &expectations); err != nil {
		t.Fatal(err)
	}
	return expectations
}

// TestExamples discovers every source under examples/ and checks it
// against the recorded stdout, stderr, status and failure stage. Valid
// and runtime-error programs run on both engines; front-end failures
// must stop before IR generation.
func TestExamples(t *testing.T) {
	expectations := loadExpectations(t)

	entries, err := os.ReadDir("examples")
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, entry := range entries {
		name := entry.Name()
		if filepath.Ext(name) != ".src" {
			continue
		}
		seen[name] = true
		exp, ok := expectations[name]
		if !ok {
			t.Errorf("examples/%s has no expectation", name)
			continue
		}
		path := filepath.Join("examples", name)
		t.Run(name, func(t *testing.T) {
			out, errOut, code := runCLI(t, "", path)
			if out != exp.Stdout || errOut != exp.Stderr || code != exp.Status {
				t.Errorf("got (%q, %q, %d), want (%q, %q, %d)",
					out, errOut, code, exp.Stdout, exp.Stderr, exp.Status)
			}

			if exp.Stage == "run" {
				vmOut, vmErr, vmCode := runCLI(t, "", "-vm", path)
				if vmOut != exp.Stdout || vmErr != exp.Stderr || vmCode != exp.Status {
					t.Errorf("vm: got (%q, %q, %d), want (%q, %q, %d)",
						vmOut, vmErr, vmCode, exp.Stdout, exp.Stderr, exp.Status)
				}
				return
			}

			irOut, _, irCode := runCLI(t, "", "-ir", path)
			if irCode != 1 {
				t.Errorf("front-end failure must fail -ir too, got status %d", irCode)
			}
			if irOut != "" {
				t.Errorf("-ir produced a listing for a front-end failure: %q", irOut)
			}
		})
	}

	for name := range expectations {
		if !seen[name] {
			t.Errorf("expectation for %q has no source file", name)
		}
	}
}
