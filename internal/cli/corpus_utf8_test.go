package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func TestCorpusUTF8Writes(t *testing.T) {
	root := os.Getenv("ERAFMT_CORPUS_UTF8")
	if root == "" {
		t.Skip("set ERAFMT_CORPUS_UTF8 to verify UTF-8 writes using temporary copies")
	}
	base, inputEncoding, inputEncodingName := corpusOptions(t)
	paths, errs := discoverTargets([]string{root})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	type sampleKey struct {
		encoding        encodingKind
		bom             bool
		status          string
		diagnosticClass string
		changed         bool
		selectNone      bool
	}
	selected := make(map[sampleKey]int)
	for _, selectNone := range []bool{false, true} {
		options := base
		if selectNone {
			options.Select = []format.RuleID{}
		}
		for _, target := range paths {
			source := target.path
			original, err := os.ReadFile(source)
			if err != nil {
				t.Fatal(err)
			}
			doc, decodeErr := decodeSourceWithEncoding(original, inputEncoding)
			status, diagnosticClass := "fatal", "error"
			want := original
			changed := false
			if decodeErr == nil {
				r := format.FormatWithOptions(doc.text, kindForPath(source), options)
				status, diagnosticClass = profileDiagnosticClass(r.Diagnostics)
				if status != "fatal" {
					if err := checkSourcePreservedOptions(doc.text, r.Output, preservationOptionsFor(options)); err != nil {
						t.Fatal(err)
					}
					want, err = encodeOutput(doc, r.Output, true)
					if err != nil {
						t.Fatal(err)
					}
					changed = !bytes.Equal(original, want)
				}
			}
			key := sampleKey{encoding: doc.encoding, bom: len(doc.bom) != 0, status: status, diagnosticClass: diagnosticClass, changed: changed, selectNone: selectNone}
			if decodeErr != nil {
				key = sampleKey{status: "encoding-error", diagnosticClass: "error", selectNone: selectNone}
			}
			if selected[key] >= 2 {
				continue
			}
			selected[key]++
			t.Run(fmt.Sprintf("%d/bom=%t/%s/%s/changed=%t/select-none=%t/%s", key.encoding, key.bom, key.status, key.diagnosticClass, key.changed, selectNone, filepath.Base(source)), func(t *testing.T) {
				verifyProfileWrites(t, source, original, want, options, inputEncodingName, status, diagnosticClass)
			})
			unchanged, err := os.ReadFile(source)
			if err != nil || !bytes.Equal(unchanged, original) {
				t.Fatalf("source sample changed: %v", err)
			}
		}
	}
	if len(selected) == 0 {
		t.Fatal("no source samples were verified")
	}
	t.Logf("representatives by encoding, diagnostic status, replacement, and selection: %v", selected)
}

func TestCorpusUTF8WritesIncludesWarningRepresentative(t *testing.T) {
	root := t.TempDir()
	clean := []byte{0xef, 0xbb, 0xbf, '@', 'F', '\n', ' ', ' ', ' ', ' ', 'R', 'E', 'T', 'U', 'R', 'N', ' ', '1', '\n'}
	if err := os.WriteFile(filepath.Join(root, "a-clean.ERB"), clean, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b-clean.ERB"), clean, 0o640); err != nil {
		t.Fatal(err)
	}
	dirty := []byte{0xef, 0xbb, 0xbf, '@', 'F', '\n', 'R', 'E', 'T', 'U', 'R', 'N', ' ', '1', '+', '2', '\n'}
	if err := os.WriteFile(filepath.Join(root, "z-dirty.ERB"), dirty, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "warning.ERB"), []byte("@F\nREPEAT 1-1\nREND\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "partial.ERB"), []byte("@F\nFUTURECOMMAND A+B\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fatal.ERB"), []byte("@F[1]\nRETURN 1\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "decode-error.ERB"), []byte{0xef, 0xbb, 0xbf, 0xc3, 0x28}, 0o640); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCorpusUTF8Writes$", "-test.v")
	cmd.Env = filteredTestEnv("ERAFMT_CORPUS_UTF8", "ERAFMT_CORPUS_INPUT_ENCODING", "ERAFMT_CORPUS_DIALECT", "ERAFMT_CORPUS_ALLOW_FULLWIDTH_SPACE", "ERAFMT_CORPUS_CONTINUATION_SEPARATOR")
	cmd.Env = append(cmd.Env, "ERAFMT_CORPUS_UTF8="+root, "ERAFMT_CORPUS_INPUT_ENCODING=auto", "ERAFMT_CORPUS_DIALECT=common", "ERAFMT_CORPUS_ALLOW_FULLWIDTH_SPACE=false")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("UTF-8 representative child failed: %v\n%s", err, out)
	}
	if !bytes.Contains(out, []byte("warning.ERB")) {
		t.Fatalf("warning representative was not selected after two clean files:\n%s", out)
	}
	if !bytes.Contains(out, []byte("z-dirty.ERB")) {
		t.Fatalf("changed UTF-8+BOM representative was not selected:\n%s", out)
	}
}
