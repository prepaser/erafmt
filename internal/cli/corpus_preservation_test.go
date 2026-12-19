package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func TestCheckSourcePreservedAllowsLayoutTrivia(t *testing.T) {
	original := []byte("@F\r\nIF A+B\r\nPRINTV  raw  \r\n{\r\n  raw   \r\n}\r\n;note  \r\n\r\n")
	formatted := []byte("@F\n    IF A + B\n        PRINTV  raw  \n    {\n  raw   \n        }\n; note\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsFormConditionalSpacing(t *testing.T) {
	original := []byte("@F\nPRINTFORM before \\@ A + B ? yes # no \\@ after\n")
	formatted := []byte("@F\nPRINTFORM before \\@ A+B? yes # no \\@ after\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	original = []byte("@F\nPRINTFORM \\@ A+B ? \"literal ( # in branch\" # result \\@\n")
	formatted = []byte("@F\nPRINTFORM \\@ A + B ? \"literal ( # in branch\" # result \\@\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() literal branch error = %v", err)
	}
}

func TestCheckSourcePreservedRejectsPayloadChanges(t *testing.T) {
	tests := []struct {
		name, original, formatted string
	}{
		{"printv raw text", "@F\nPRINTV raw text\n", "@F\nPRINTV changed text\n"},
		{"form literal", "@F\nPRINTFORM literal  { A + 1 }  tail\n", "@F\nPRINTFORM changed  {A+1}  tail\n"},
		{"quoted expression", "@F\nIF A + \"quoted text\"\n", "@F\nIF A+\"quoted  text\"\n"},
		{"macro body", "@F\nIF [[A + B]]\n", "@F\nIF [[A+B]]\n"},
		{"assignment rhs", "@F\nA = \"raw  value\"\n", "@F\nA = \"raw value\"\n"},
		{"numeric rhs token", "@F\nLOCAL=1+2\n", "@F\nLOCAL = 1 + 3\n"},
		{"numeric rhs comment", "@F\nLOCAL=1+2  ; note\n", "@F\nLOCAL = 1 + 2 ; note\n"},
		{"string rhs", "@F\nLOCALS=1+2\n", "@F\nLOCALS = 1 + 2\n"},
		{"unresolved rhs", "@F\nVALUE=1+2\n", "@F\nVALUE = 1 + 2\n"},
		{"private string", "@F\n#DIMS Value\nValue=1+2\n", "@F\n#DIMS Value\nValue = 1 + 2\n"},
		{"private scope", "@F\n#DIM Value\n@G\nValue=1+2\n", "@F\n#DIM Value\n@G\nValue = 1 + 2\n"},
		{"assignment rhs tail", "@F\nA = raw  \n", "@F\nA = raw\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkSourcePreserved([]byte(tt.original), []byte(tt.formatted)); err == nil {
				t.Fatal("checkSourcePreserved() accepted a payload change")
			}
		})
	}
}

func TestCheckSourcePreservedAllowsAssignmentSpacing(t *testing.T) {
	separator := " "
	options := format.Options{ContinuationSeparator: &separator}
	source := []byte("@F\n#DIM DYNAMIC Value,4\nA= \"raw value\"\nLOCAL=10/(MYVAR:0-1)\nFLAG:\"x:y\"=1,2+3  ; note\nValue:1=1+2\n{\nValue:0=10/\n (MYVAR:0-1)\n}\n")
	result := format.FormatWithOptions(source, format.ERB, options)
	if err := checkSourcePreservedOptions(source, result.Output, preservationOptionsFor(options)); err != nil || len(result.Diagnostics) != 0 {
		t.Fatalf("output=%q diagnostics=%v err=%v", result.Output, result.Diagnostics, err)
	}
}

func TestAssignmentPreservationDeclarations(t *testing.T) {
	for _, src := range []string{
		"@F\n#DIM Foo,10,10\nFoo:0=1+2\n",
		"@F\n#DIM Foo,10\nFoo:0:0=1+2\n",
		"@F\n#DIM Foo,10,10\nFoo::0=1+2\n",
		"@F\nCDFLAG=1+2\n",
		"@F\n#DIM Foo,1=1,2\nFoo:0=1+2\n",
		"@F\n#DIM Foo,10,10=0\nFoo:0:0=1+2\n",
		"@F\n#DIM Foo\n;#;#DIMS Foo\nFoo=1+2\n",
		"@F\nA=1+2\nVARS A\n",
		"@F\nA=1+2\nVARS a\n",
		"@F\n#DIM Foo\nFoo=1+2\nVARS foo\n",
	} {
		changed := strings.ReplaceAll(src, "1+2", "1 + 2")
		if err := checkSourcePreserved([]byte(src), []byte(changed)); err == nil {
			t.Errorf("accepted payload change in %q", src)
		}
	}
	separator := " "
	src := []byte("@F\nA=1+2\n{\nVARS\n A\n}\n")
	changed := []byte(strings.ReplaceAll(string(src), "1+2", "1 + 2"))
	if err := checkSourcePreservedOptions(src, changed, sourcePreservationOptions{continuationSeparator: &separator}); err == nil {
		t.Error("accepted mutation before continued VARS declaration")
	}
	for _, skipped := range []string{"#DIMS Foo", "@IGNORED", "VARS Foo"} {
		src := []byte("@F\n#DIM Foo\n[SKIPSTART]\n" + skipped + "\n[ SKIPEND ] ; end\nFoo=1+2\n")
		r := format.FormatWithOptions(src, format.ERB, format.Options{})
		if err := checkSourcePreserved(src, r.Output); err != nil || !bytes.Contains(r.Output, []byte("Foo = 1 + 2")) {
			t.Errorf("skipped=%q output=%q: %v", skipped, r.Output, err)
		}
	}
}

func TestCheckSourcePreservedAllowsIndexedAndUnicodeAssignments(t *testing.T) {
	original := []byte("@F\nLOCAL:(OFFSET+LOCAL:20) = TEQUIP:ARG:OFFSET\nαβ:(IDX+1)=\"raw\"\n")
	formatted := []byte("@F\nLOCAL : ( OFFSET + LOCAL : 20 ) = TEQUIP:ARG:OFFSET\nαβ : ( IDX + 1 ) =\"raw\"\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	numeric := []byte("@F\nFLAG:2X2 = 1\n")
	numericFormatted := []byte("@F\nFLAG:2 X2 = 1\n")
	if err := checkSourcePreserved(numeric, numericFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() numeric boundary error = %v", err)
	}
	ternary := []byte("@F\nVALUE:(A == B:C?D#E) = 0\n")
	ternaryFormatted := []byte("@F\nVALUE:(A == B:C ? D # E) = 0\n")
	if err := checkSourcePreserved(ternary, ternaryFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() ternary LHS error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsIncrementSpacing(t *testing.T) {
	original := []byte("@F\n++LOCAL:(IDX+1)\nCOUNT:IDX-- ; keep  \n")
	formatted := []byte("@F\n++ LOCAL : ( IDX + 1 )\nCOUNT : IDX --  ; keep\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsCompoundAssignmentExpressionSpacing(t *testing.T) {
	original := []byte("@F\nA += B + \"raw text\"\n")
	formatted := []byte("@F\nA += B+\"raw text\"\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsCommandSeparatorSpacing(t *testing.T) {
	original := []byte("@F\nPRINTV   raw text\n")
	formatted := []byte("@F\nPRINTV raw text\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	if err := checkSourcePreserved([]byte("@F\nPRINTV \n"), []byte("@F\nPRINTV\n")); err != nil {
		t.Fatalf("checkSourcePreserved() empty PRINTV error = %v", err)
	}
	raw := []byte("@F\nPRINTV 'raw  '\n")
	changed := []byte("@F\nPRINTV 'raw'\n")
	if err := checkSourcePreserved(raw, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted PRINTV raw trailing payload change")
	}
}

func TestCheckSourcePreservedRejectsFormCommandSeparatorChange(t *testing.T) {
	original := []byte("@F\nPRINTFORM   literal\n")
	formatted := []byte("@F\nPRINTFORM literal\n")
	if err := checkSourcePreserved(original, formatted); err == nil {
		t.Fatal("checkSourcePreserved() accepted a FORM command separator change")
	}
}

func TestCheckSourcePreservedFormPayloadIsNotAssignment(t *testing.T) {
	original := []byte("@F\nPRINTFORML =%CENTER(F(A,B),42)%=\n")
	r := format.FormatWithOptions(original, format.ERB, format.Options{})
	if len(r.Diagnostics) != 0 || bytes.Equal(original, r.Output) {
		t.Fatalf("output=%q diagnostics=%+v", r.Output, r.Diagnostics)
	}
	if err := checkSourcePreserved(original, r.Output); err != nil {
		t.Fatal(err)
	}
	changed := bytes.Replace(r.Output, []byte("%=\n"), []byte("%X\n"), 1)
	if checkSourcePreserved(original, changed) == nil {
		t.Fatal("FORM literal mutation accepted")
	}
}

func TestCheckSourcePreservedAllowsFormCallArgumentSpacing(t *testing.T) {
	original := []byte("@F\nTRYCALLFORM PUNISHMENT_{LOCAL:1}(ARG,ARG:1)\n")
	formatted := []byte("@F\nTRYCALLFORM PUNISHMENT_{LOCAL:1}(ARG, ARG:1)\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	changedTarget := []byte("@F\nTRYCALLFORM PUNISHMENT_{LOCAL:2}(ARG, ARG:1)\n")
	if err := checkSourcePreserved(original, changedTarget); err == nil {
		t.Fatal("checkSourcePreserved() accepted a FORM target change")
	}
	changedLiteral := []byte("@F\nTRYCALLFORM PUNISHMENT_{LOCAL:1}(ARG, CHANGED)\n")
	if err := checkSourcePreserved(original, changedLiteral); err == nil {
		t.Fatal("checkSourcePreserved() accepted a call argument change")
	}
	funcOriginal := []byte("@F\nFUNC PUNISHMENT_{LOCAL:1}(ARG,ARG:1)\n")
	funcFormatted := []byte("@F\nFUNC PUNISHMENT_{LOCAL:1}(ARG, ARG:1)\n")
	if err := checkSourcePreserved(funcOriginal, funcFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() FUNC error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsNoArgTailWhitespace(t *testing.T) {
	original := []byte("@F\nDRAWLINE \nDRAWLINE ; keep  \n")
	formatted := []byte("@F\nDRAWLINE\nDRAWLINE ; keep\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	changed := []byte("@F\nDRAWLINE argument\nDRAWLINE ; keep\n")
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted a no-argument command payload")
	}
	if err := checkSourcePreserved([]byte("@F\nREUSELASTLINE   \n"), []byte("@F\nREUSELASTLINE\n")); err == nil {
		t.Fatal("checkSourcePreserved() treated RAW REUSELASTLINE as a VOID command")
	}
	if err := checkSourcePreserved([]byte("@F\nLOOP A+B\n"), []byte("@F\nLOOP A + B\n")); err != nil {
		t.Fatalf("checkSourcePreserved() LOOP expression error = %v", err)
	}
}

func TestCheckSourcePreservedOutputLogDialectRoles(t *testing.T) {
	original := []byte("@F\n    OUTPUTLOG @\"payload\"\n")
	formatted := []byte("@F\nOUTPUTLOG @\"payload\"\n")
	mutated := []byte("@F\nOUTPUTLOG @\"changed\"\n")
	for _, dialect := range []format.Dialect{format.CommonDialect, format.Emuera1824, format.EMEE} {
		if err := checkSourcePreservedDialect(original, formatted, dialect); err != nil {
			t.Fatalf("%v accepted formatting changes: %v", dialect, err)
		}
		if err := checkSourcePreservedDialect(original, mutated, dialect); err == nil {
			t.Fatalf("%v accepted OUTPUTLOG payload mutation", dialect)
		}
	}
	for _, dialect := range []format.Dialect{format.CommonDialect, format.Emuera1824} {
		if !isNoArgCommandDialect("OUTPUTLOG", dialect) {
			t.Fatalf("%v did not classify OUTPUTLOG as no-argument", dialect)
		}
	}
	if isNoArgCommandDialect("OUTPUTLOG", format.EMEE) {
		t.Fatal("EMEE classified OUTPUTLOG as no-argument")
	}
}

func TestCheckSourcePreservedReuseLastLineForm(t *testing.T) {
	source := []byte("@F\nREUSELASTLINE  text { A+1 } ; literal\x00  \nREUSELASTLINE\nREUSELASTLINE   \n")
	result := format.FormatWithOptions(source, format.ERB, format.Options{})
	if bytes.Equal(source, result.Output) {
		t.Fatal("formatter did not change the REUSELASTLINE FORM expression")
	}
	if err := checkSourcePreserved(source, result.Output); err != nil {
		t.Fatalf("checkSourcePreserved() rejected formatter changes: %v", err)
	}

	mutations := []struct {
		name string
		out  []byte
	}{
		{
			name: "command separator padding",
			out:  []byte("@F\nREUSELASTLINE text { A+1 } ; literal\x00  \nREUSELASTLINE\nREUSELASTLINE   \n"),
		},
		{
			name: "literal payload",
			out:  []byte("@F\nREUSELASTLINE  text { A+1 } ; changed\x00  \nREUSELASTLINE\nREUSELASTLINE   \n"),
		},
		{
			name: "semicolon payload",
			out:  []byte("@F\nREUSELASTLINE  text { A+1 } ;literal\x00  \nREUSELASTLINE\nREUSELASTLINE   \n"),
		},
		{
			name: "nul payload",
			out:  []byte("@F\nREUSELASTLINE  text { A+1 } ; literal\x01  \nREUSELASTLINE\nREUSELASTLINE   \n"),
		},
		{
			name: "nullable padding",
			out:  []byte("@F\nREUSELASTLINE  text { A+1 } ; literal\x00  \nREUSELASTLINE\nREUSELASTLINE\n"),
		},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			if err := checkSourcePreserved(source, mutation.out); err == nil {
				t.Fatal("checkSourcePreserved() accepted a REUSELASTLINE payload mutation")
			}
		})
	}
}

func TestCheckSourcePreservedDistinguishesConsumedSemicolon(t *testing.T) {
	original := []byte("@F\nIF;A\n")
	formatted := []byte("@F\nIF ;A\n")
	if err := checkSourcePreserved(original, formatted); err == nil {
		t.Fatal("checkSourcePreserved() collapsed consumed semicolon spacing")
	}
	commentOriginal := []byte("@F\n;comment  \n")
	commentFormatted := []byte("@F\n; comment\n")
	if err := checkSourcePreserved(commentOriginal, commentFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() comment trailing whitespace error = %v", err)
	}
	commentChanged := []byte("@F\n;changed\n")
	if err := checkSourcePreserved(commentOriginal, commentChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted comment interior change")
	}
}

func TestCheckSourcePreservedProtectsDefineAndContinuationBodies(t *testing.T) {
	tests := []struct {
		name, original, formatted string
	}{
		{"define body", "#DEFINE X  raw  body\n", "#DEFINE X raw body\n"},
		{"continuation blank", "@F\n{\n\nraw\n}\n", "@F\n{\nraw\n}\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkSourcePreserved([]byte(tt.original), []byte(tt.formatted)); err == nil {
				t.Fatal("checkSourcePreserved() accepted a protected body change")
			}
		})
	}
}

func TestCheckSourcePreservedAllowsDefineBoundarySpacing(t *testing.T) {
	if err := checkSourcePreserved([]byte("#DEFINE\tX\t raw  body\n"), []byte("#DEFINE X raw  body\n")); err != nil {
		t.Fatal(err)
	}
}

func TestCheckSourcePreservedAllowsPrintVExpressionSpacing(t *testing.T) {
	original := []byte("@F\nPRINTV A + B , C\n")
	formatted := []byte("@F\nPRINTV A+B, C\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsFormConditionalApostrophe(t *testing.T) {
	original := []byte("@F\nCALL F(@\"literal\\@ GETBIT(LOOKUP_VALUE(A,B),C) ? isn't it? # false\\@literal\",2,\"l\")\n")
	formatted := []byte("@F\nCALL F(@\"literal\\@ GETBIT(LOOKUP_VALUE(A, B), C) ? isn't it? # false\\@literal\", 2, \"l\")\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	original = []byte("@F\nCALL F(@\"x \\@ VALUE!=\"\"?yes#\\@\")\n")
	formatted = []byte("@F\nCALL F(@\"x \\@ VALUE != \"\"?yes#\\@\")\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() empty branch error = %v", err)
	}
}

func TestCheckSourcePreservedAllowsConditionalInsideFormIsland(t *testing.T) {
	original := []byte(`@F
PRINTFORML before %\@ CFLAG:KEY ? %JOIN_TEXT(LOOKUP_TEXT(30),"suffix")% # fallback \@% after
`)
	formatted := []byte(`@F
PRINTFORML before %\@ CFLAG:KEY ? %JOIN_TEXT(LOOKUP_TEXT(30), "suffix")% # fallback \@% after
`)
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("conditional FORM island spacing: %v", err)
	}
	changed := []byte(`@F
PRINTFORML before %\@ CFLAG:KEY ? %JOIN_TEXT(LOOKUP_TEXT(31), "suffix")% # fallback \@% after
`)
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted a nested FORM island payload change")
	}
}

func TestCheckSourcePreservedAllowsNestedDataFormConditionalSpacing(t *testing.T) {
	original := []byte(`@F
DATAFORM %WRAP_TEXT(@"text %GET_TEXT()% \@ ARGS == "a" ? first %SELECT_TEXT("alpha")% # second %SELECT_TEXT("beta",,TARGET)% \@ tail")%`)
	formatted := []byte(`@F
DATAFORM %WRAP_TEXT(@"text %GET_TEXT()% \@ ARGS == "a" ? first %SELECT_TEXT("alpha")% # second %SELECT_TEXT("beta",, TARGET)% \@ tail")%`)
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
}

func TestCheckSourcePreservedProtectsNestedPrintVAtoms(t *testing.T) {
	original := []byte("@F\nPRINTV OUTER(INNER('raw\\,  text',A+B),C+D)\n")
	formatted := []byte("@F\nPRINTV OUTER(INNER( 'raw\\,  text', A + B ), C + D)\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	changed := []byte("@F\nPRINTV OUTER(INNER( 'raw\\, text', A + B ), C + D)\n")
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted a PRINTV atom payload change")
	}
	quoted := []byte("@F\nPRINTV \"quoted ' text\",A+B\n")
	quotedFormatted := []byte("@F\nPRINTV \"quoted ' text\", A + B\n")
	if err := checkSourcePreserved(quoted, quotedFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() misclassified quoted apostrophe: %v", err)
	}
}

func TestCheckSourcePreservedFingerprintsQuotedFormAtoms(t *testing.T) {
	original := []byte(`@F
CALL F(@"prefix%G(@"<x>%H("literal")%</x>", ,)%suffix")
`)
	formatted := []byte(`@F
CALL F(@"prefix%G(@"<x>%H("literal")%</x>",,)%suffix")
`)
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	changed := []byte(`@F
CALL F(@"prefix%G(@"<x>%H("changed")%</x>",,)%suffix")
`)
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted a quoted FORM literal change")
	}
}

func TestCheckSourcePreservedAllowsQuotedFormModuloSpacing(t *testing.T) {
	o := []byte("@F\nRETURNF @\"%ARGS+(\" \"*(ARG-(STRLENS(ARGS)%ARG)))%\"\n")
	f := []byte("@F\nRETURNF @\"%ARGS + (\" \" * (ARG - (STRLENS(ARGS) % ARG)))%\"\n")
	if err := checkSourcePreserved(o, f); err != nil {
		t.Fatalf("checkSourcePreserved() error = %v", err)
	}
	original := []byte("@F\nPRINTFORM \"literal { A + B }\"\n")
	formatted := []byte("@F\nPRINTFORM \"literal {A + B}\"\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("checkSourcePreserved() did not recognize FORM island: %v", err)
	}
}

func TestCheckSourcePreservedAllowsQualifiedVariablesAndBareCondition(t *testing.T) {
	original := []byte("@ F\nLOCAL @ FUNC : 0 = A+B\nRETURNF \\@ A+B?yes;keep  \\@\n")
	formatted := []byte("@F\nLOCAL@FUNC:0 = A+B\nRETURNF \\@ A + B ?yes;keep  \\@\n")
	if err := checkSourcePreserved(original, formatted); err != nil {
		t.Fatalf("qualified variable or bare FORM condition: %v", err)
	}
	changed := []byte("@F\nLOCAL@OTHER:0 = A+B\nRETURNF \\@ A + B ?yes;keep  \\@\n")
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("checkSourcePreserved() accepted a qualified variable change")
	}
	changedBranch := []byte("@F\nLOCAL@FUNC:0 = A+B\nRETURNF \\@ A + B ?changed;keep  \\@\n")
	if err := checkSourcePreserved(original, changedBranch); err == nil {
		t.Fatal("checkSourcePreserved() accepted a bare FORM branch change")
	}
}

func TestPreservationScopedDeclarationsAndMarkers(t *testing.T) {
	for _, tc := range []struct {
		src, out         string
		dialect          format.Dialect
		fullwidth, valid bool
	}{
		{"@F\n;!;[SKIPSTART]\nRETURN 0\n;!;[SKIPEND]\nRETURN 1+2\n", "@F\n;!;[SKIPSTART]\nRETURN 0\n;!;[SKIPEND]\nRETURN 1 + 2\n", format.EMEE, false, true},
		{"@F\n;^;VARS A\nA=1+2\n", "@F\n;^;VARS A\nA=1 + 2\n", format.CommonDialect, false, true},
		{"@F\n;!;　;!;VARS A\nA=1+2\n", "@F\n;!;　;!;VARS A\nA=1 + 2\n", format.EMEE, true, false},
		{"@F\nVARS [[SLOT]]\nA=1+2\n", "@F\nVARS [[SLOT]]\nA=1 + 2\n", format.EMEE, false, false},
		{"@F\nVARI A\nA=1+2\n", "@F\nVARI A\nA=1 + 2\n", format.EMEE, false, false},
		{"@F\n{\nVARS LOCA\n}\nLOCAL=1+2\n", "@F\n{\nVARS LOCA\n}\nLOCAL=1 + 2\n", format.EMEE, false, false},
		{"@F\n#DIM Foo,3\nFoo:RESULTS=1+2\n", "@F\n#DIM Foo,3\nFoo:RESULTS=1 + 2\n", format.EMEE, false, false},
		{"@F\n#DIM Foo,3\nFoo:0=1+2\n", "@F\n#DIM Foo,3\nFoo:0=1 + 2\n", format.EMEE, false, true},
		{"@F\nDA:LOCALS:0=1+2\n", "@F\nDA:LOCALS:0=1 + 2\n", format.EMEE, false, false},
		{"@F\nFLAG:\"name\"=1+2\n", "@F\nFLAG:\"name\"=1 + 2\n", format.EMEE, false, true},
	} {
		err := checkSourcePreservedOptions([]byte(tc.src), []byte(tc.out), sourcePreservationOptions{dialect: tc.dialect, allowFullwidthSpace: tc.fullwidth})
		if (err == nil) != tc.valid {
			t.Errorf("%q: %v", tc.src, err)
		}
	}
}
