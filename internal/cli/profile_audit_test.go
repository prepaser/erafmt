package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func TestFallbackProfileRepresentativeWrites(t *testing.T) {
	utf16, err := encodeSource(sourceDocument{encoding: encodingUTF16LE, bom: []byte{0xff, 0xfe}}, []byte("@F\r\nPRINTL 日本語\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{name: "cp932", data: []byte("@F\r\nPRINTL \x93\xfa\x96\x7b\x8c\xea\r\n")},
		{name: "utf8-bom", data: append([]byte{0xef, 0xbb, 0xbf}, []byte("@F\r\nPRINTL 日本語\r\n")...)},
		{name: "utf16le-bom", data: utf16},
		{name: "continuation", data: []byte("@F\n{\nRETURN 1+2\n}\n")},
		{name: "warning", data: []byte("@F\r\nREPEAT 1-1\r\nREND\r\n")},
		{name: "partial", data: []byte("@F\r\nFUTURECOMMAND A+B\r\n")},
		{name: "fatal", data: []byte("@F[1]\r\nRETURN 1\r\n")},
		{name: "malformed-utf8-bom", data: []byte{0xef, 0xbb, 0xbf, 0xc3, 0x28}, wantErr: true},
		{name: "utf32-bom", data: []byte{0xff, 0xfe, 0x00, 0x00, 0x41, 0x00, 0x00, 0x00}, wantErr: true},
	}
	for _, tc := range cases {
		for _, selectNone := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/select-none=%t", tc.name, selectNone), func(t *testing.T) {
				separator := " "
				options := format.Options{ContinuationSeparator: &separator}
				if selectNone {
					options.Select = []format.RuleID{}
				}
				status, class, want := "fatal", "error", tc.data
				doc, err := decodeSourceWithEncoding(tc.data, inputEncodingCP932Fallback)
				if (err != nil) != tc.wantErr {
					t.Fatalf("decode error=%v wantErr=%t", err, tc.wantErr)
				}
				if err == nil {
					r := format.FormatWithOptions(doc.text, format.ERB, options)
					status, class = profileDiagnosticClass(r.Diagnostics)
					if status != "fatal" {
						want, err = encodeOutput(doc, r.Output, true)
						if err != nil {
							t.Fatal(err)
						}
					}
				}
				verifyProfileWrites(t, "sample.ERB", tc.data, want, options, "cp932-fallback", status, class)
			})
		}
	}
}

func profileWriteArgs(options format.Options, encoding, path string) []string {
	args := []string{"--utf8", "-w", "--input-encoding=" + encoding, "--dialect=" + reportDialect(options.Dialect), "--diagnostic-format=json"}
	if options.Select != nil && len(options.Select) == 0 {
		args = append(args, "--select=none")
	}
	if options.ContinuationSeparator != nil {
		args = append(args, "--continuation-separator="+*options.ContinuationSeparator)
	}
	if options.AllowFullwidthSpace {
		args = append(args, "--allow-fullwidth-space")
	}
	return append(args, path)
}

type profilePass struct {
	code  int
	class string
}

func verifyProfileWrites(t *testing.T, name string, original, want []byte, options format.Options, encoding, status, class string) [2]profilePass {
	t.Helper()
	path := filepath.Join(t.TempDir(), filepath.Base(name))
	if err := os.WriteFile(path, original, 0o640); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	wantCode := 0
	if status != "complete" {
		wantCode = 2
	}
	args := profileWriteArgs(options, encoding, path)
	var passes [2]profilePass
	for i := range passes {
		var out, diagnostics bytes.Buffer
		code := Run(args, unreadableInput{}, &out, &diagnostics)
		gotStatus, gotClass := profileCLIStatus(t, diagnostics.Bytes())
		if code != wantCode || out.Len() != 0 || gotStatus != status || gotClass != class {
			t.Fatalf("%s pass=%d code=%d status=%s/%s want=%d %s/%s output=%q diagnostics=%q", name, i+1, code, gotStatus, gotClass, wantCode, status, class, out.String(), diagnostics.String())
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s pass=%d output mismatch: %v", name, i+1, err)
		}
		passes[i] = profilePass{code, gotClass}
	}
	if after, err := os.Stat(path); err != nil || after.Mode() != before.Mode() {
		t.Fatalf("%s file mode changed: %v", name, err)
	}
	return passes
}
