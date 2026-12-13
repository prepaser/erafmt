package cli

import (
	"bytes"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func TestCheckSourcePreservedDialectProfiles(t *testing.T) {
	common := []byte("@F\nINPUTS text, 1\nPRINTVN A+B\nPRINTFORMN literal {A+B}\nCUSTOMDRAWLINE  raw  \n")
	changed := []byte("@F\nINPUTS text, 2\nPRINTVN A + B\nPRINTFORMN literal {A + B}\nCUSTOMDRAWLINE raw\n")
	if err := checkSourcePreservedDialect(common, changed, format.CommonDialect); err == nil {
		t.Fatal("common dialect accepted unsupported INPUTS/N or raw payload changes")
	}
	if err := checkSourcePreservedDialect(common, changed, format.EMEE); err == nil {
		t.Fatal("EMEE dialect accepted a changed INPUTS value or raw payload")
	}
	plain := []byte("@F\nPRINTPLAINFORM raw {A+1}\n")
	plainFormatted := []byte("@F\nPRINTPLAINFORM raw {A + 1}\n")
	if err := checkSourcePreserved(plain, plainFormatted); err != nil {
		t.Fatalf("checkSourcePreserved() rejected a PRINTPLAINFORM island edit: %v", err)
	}
	plainChanged := []byte("@F\nPRINTPLAINFORM changed {A + 1}\n")
	if err := checkSourcePreserved(plain, plainChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a PRINTPLAINFORM literal change")
	}
	plainSeparator := []byte("@F\nPRINTPLAINFORM  raw {A + 1}\n")
	if err := checkSourcePreserved(plain, plainSeparator); err == nil {
		t.Fatal("checkSourcePreserved() accepted a PRINTPLAINFORM separator change")
	}
	emee := []byte("@F\nINPUTS raw {A+1}, 1+0, 2\nPRINTVN A+B\nPRINTFORMN literal {A+B}\n")
	emeeFormatted := []byte("@F\nINPUTS raw {A + 1}, 1 + 0, 2\nPRINTVN A + B\nPRINTFORMN literal {A + B}\n")
	if err := checkSourcePreservedDialect(emee, emeeFormatted, format.EMEE); err != nil {
		t.Fatalf("EMEE mixed/input profiles: %v", err)
	}
	commonInput := []byte("@F\nINPUTS raw {A+1}, 1+0, 2\n")
	commonInputFormatted := []byte("@F\nINPUTS raw {A + 1}, 1 + 0, 2\n")
	if err := checkSourcePreservedDialect(commonInput, commonInputFormatted, format.CommonDialect); err == nil {
		t.Fatal("common dialect accepted top-level INPUTS fields")
	}
}

func TestCheckSourcePreservedNextRegisteredProfiles(t *testing.T) {
	times := []byte("@F\nTIMES X : 0 , 1.25e-2\n")
	timesFormatted := []byte("@F\nTIMES X:0, 1.25e-2\n")
	if err := checkSourcePreserved(times, timesFormatted); err != nil {
		t.Fatalf("TIMES spacing: %v", err)
	}
	timesChanged := []byte("@F\nTIMES X:0, 1.25e-3\n")
	if err := checkSourcePreserved(times, timesChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a TIMES coefficient change")
	}
	data := []byte("@F\nPRINTDATA X : 0\nSTRDATA NAME : 0\n")
	dataFormatted := []byte("@F\nPRINTDATA X:0\nSTRDATA NAME:0\n")
	if err := checkSourcePreserved(data, dataFormatted); err != nil {
		t.Fatalf("variable data command spacing: %v", err)
	}
	dataChanged := []byte("@F\nPRINTDATA X:1\nSTRDATA NAME:0\n")
	if err := checkSourcePreserved(data, dataChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a variable payload change")
	}
	extra := []byte("@F\nSPLIT A+B, \"x\", OUT : 0, COUNT : 1\nSWAP OUT : 0, OTHER : 1\n")
	extraFormatted := []byte("@F\nSPLIT A + B, \"x\", OUT:0, COUNT:1\nSWAP OUT:0, OTHER:1\n")
	if err := checkSourcePreserved(extra, extraFormatted); err != nil {
		t.Fatalf("SPLIT/SWAP spacing: %v", err)
	}
	binput := []byte("@F\nBINPUT A+B, 1\nBINPUTS raw {A+1}, 2\n")
	binputFormatted := []byte("@F\nBINPUT A + B, 1\nBINPUTS raw {A + 1}, 2\n")
	if err := checkSourcePreservedDialect(binput, binputFormatted, format.EMEE); err != nil {
		t.Fatalf("EMEE BINPUT spacing: %v", err)
	}
	if err := checkSourcePreservedDialect(binput, binputFormatted, format.CommonDialect); err == nil {
		t.Fatal("common dialect accepted EMEE-only BINPUT syntax")
	}
}

func TestCheckSourcePreservedExtendedCommandProfiles(t *testing.T) {
	base := []byte("@F\nRESETCOLOR   ; keep  \nBEGIN  raw text  \nSTRLEN raw;keep\n")
	baseFormatted := []byte("@F\nRESETCOLOR ; keep\nBEGIN  raw text  \nSTRLEN raw;keep\n")
	if err := checkSourcePreservedDialect(base, baseFormatted, format.CommonDialect); err != nil {
		t.Fatalf("base command profiles: %v", err)
	}
	baseChanged := []byte("@F\nRESETCOLOR argument\nBEGIN  raw text  \nSTRLEN raw;keep\n")
	if err := checkSourcePreservedDialect(base, baseChanged, format.CommonDialect); err == nil {
		t.Fatal("accepted a no-argument command payload")
	}
	rawChanged := []byte("@F\nRESETCOLOR   ; keep  \nBEGIN  changed text  \nSTRLEN raw;keep\n")
	if err := checkSourcePreservedDialect(base, rawChanged, format.CommonDialect); err == nil {
		t.Fatal("accepted a raw command payload change")
	}

	modern := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1+2\nPLAYSOUND \"sound\", 1+0\nTOOLTIP_SETCOLOR 1+2, 3+4\nSETBGIMAGE  image ; raw { A+1 } tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT, 1+0\n")
	modernFormatted := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1 + 2\nPLAYSOUND \"sound\", 1 + 0\nTOOLTIP_SETCOLOR 1 + 2, 3 + 4\nSETBGIMAGE image ; raw {A + 1} tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT, 1 + 0\n")
	if err := checkSourcePreservedDialect(modern, modernFormatted, format.EMEE); err != nil {
		t.Fatalf("modern command profiles: %v", err)
	}
	modernChanged := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1 + 3\nPLAYSOUND \"sound\", 1 + 0\nTOOLTIP_SETCOLOR 1 + 2, 3 + 4\nSETBGIMAGE image ; raw {A + 1} tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT, 1 + 0\n")
	if err := checkSourcePreservedDialect(modern, modernChanged, format.EMEE); err == nil {
		t.Fatal("accepted a scalar value change")
	}
	keywordChanged := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1 + 2\nPLAYSOUND \"sound\", 1 + 0\nTOOLTIP_SETCOLOR 1 + 2, 3 + 4\nSETBGIMAGE image ; raw {A + 1} tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT, 2 + 0\n")
	if err := checkSourcePreservedDialect(modern, keywordChanged, format.EMEE); err == nil {
		t.Fatal("accepted a keyword/value change")
	}
	keywordOnlyChanged := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1 + 2\nPLAYSOUND \"sound\", 1 + 0\nTOOLTIP_SETCOLOR 1 + 2, 3 + 4\nSETBGIMAGE image ; raw {A + 1} tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT2, 1 + 0\n")
	if err := checkSourcePreservedDialect(modern, keywordOnlyChanged, format.EMEE); err == nil {
		t.Fatal("accepted a keyword change")
	}
	if err := checkSourcePreservedDialect(modern, modernFormatted, format.CommonDialect); err == nil {
		t.Fatal("accepted modern-only command profiles in the common dialect")
	}
	formLiteralChanged := []byte("@F\nFORCE_BEGIN  raw text\nAWAIT 1 + 2\nPLAYSOUND \"sound\", 1 + 0\nTOOLTIP_SETCOLOR 1 + 2, 3 + 4\nSETBGIMAGE image ; changed {A + 1} tail\nVARSIZE FLAG\nDT_COLUMN_OPTIONS \"db\", \"col\", DEFAULT, 1 + 0\n")
	if err := checkSourcePreservedDialect(modern, formLiteralChanged, format.EMEE); err == nil {
		t.Fatal("accepted a FORM_STR_ANY literal change")
	}
}

func TestCheckSourcePreservedProtectsMarkedFormIsland(t *testing.T) {
	original := []byte("@F\nPRINTFORM text { A + ;!; B } tail\n")
	changed := []byte("@F\nPRINTFORM text { A + ;!; C } tail\n")
	if err := checkSourcePreserved(original, changed); err == nil {
		t.Fatal("accepted a changed ;!; FORM island")
	}
	spacing := []byte("@F\nPRINTFORM text { A + ;!; B } tail\n")
	if err := checkSourcePreserved(original, spacing); err != nil {
		t.Fatalf("unchanged ;!; FORM island: %v", err)
	}
}

func TestCheckSourcePreservedMethodsGraphicsAndInlineComments(t *testing.T) {
	base := []byte("@F\nGETCHARA A+B\nGETCHARA \"literal  text\"\nLOG10 A+B\n")
	baseFormatted := []byte("@F\nGETCHARA A + B\nGETCHARA \"literal  text\"\nLOG10 A + B\n")
	if err := checkSourcePreservedDialect(base, baseFormatted, format.CommonDialect); err != nil {
		t.Fatalf("base builtin method spacing: %v", err)
	}
	baseLiteral := []byte("@F\nGETCHARA \"literal text\"\n")
	if err := checkSourcePreservedDialect(base, baseLiteral, format.CommonDialect); err == nil {
		t.Fatal("checkSourcePreserved() accepted a method string literal change")
	}
	modern := []byte("@F\nMOUSEB A+B\n")
	modernFormatted := []byte("@F\nMOUSEB A + B\n")
	if err := checkSourcePreservedDialect(modern, modernFormatted, format.EMEE); err != nil {
		t.Fatalf("modern builtin method spacing: %v", err)
	}
	if err := checkSourcePreservedDialect(modern, modernFormatted, format.CommonDialect); err == nil {
		t.Fatal("common dialect accepted a modern-only method")
	}
	shadow := []byte("@F\nVARSIZE A+B\n")
	shadowChanged := []byte("@F\nVARSIZE A + B\n")
	if err := checkSourcePreservedDialect(shadow, shadowChanged, format.EMEE); err == nil {
		t.Fatal("checkSourcePreserved() accepted a shadowed builtin command")
	}
	graphics := []byte("@F\nPRINT_SPACE (A+1)    px\nPRINT_RECT 1+2, 3, 4, 5\n")
	graphicsFormatted := []byte("@F\nPRINT_SPACE (A + 1) px\nPRINT_RECT 1 + 2, 3, 4, 5\n")
	if err := checkSourcePreservedDialect(graphics, graphicsFormatted, format.EMEE); err != nil {
		t.Fatalf("graphics spacing: %v", err)
	}
	graphicsChanged := []byte("@F\nPRINT_SPACE (A + 2) px\nPRINT_RECT 1 + 2, 3, 4, 5\n")
	if err := checkSourcePreservedDialect(graphics, graphicsChanged, format.EMEE); err == nil {
		t.Fatal("checkSourcePreserved() accepted a graphics expression change")
	}
	exponent := []byte("@F\nPRINT_RECT 1p2px, 1e2PX, 3, 4\n")
	exponentFormatted := []byte("@F\nPRINT_RECT 1p2 px, 1e2 PX, 3, 4\n")
	if err := checkSourcePreservedDialect(exponent, exponentFormatted, format.EMEE); err != nil {
		t.Fatalf("graphics exponent unit spacing: %v", err)
	}
	invalidUnit := []byte("@F\nPRINT_RECT 10px, 2, 3, 4\n")
	invalidUnitChanged := []byte("@F\nPRINT_RECT 10 px, 2, 3, 4\n")
	if err := checkSourcePreservedDialect(invalidUnit, invalidUnitChanged, format.EMEE); err == nil {
		t.Fatal("checkSourcePreserved() accepted an invalid glued pixel unit repair")
	}
	inline := []byte("@F\nRETURN A;note\nPRINT raw;note\n")
	inlineFormatted := []byte("@F\nRETURN A ; note\nPRINT raw;note\n")
	if err := checkSourcePreserved(inline, inlineFormatted); err != nil {
		t.Fatalf("inline comment prefix spacing: %v", err)
	}
	rawChanged := []byte("@F\nRETURN A ; note\nPRINT raw; note\n")
	if err := checkSourcePreserved(inline, rawChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a raw PRINT comment change")
	}
	protected := []byte("@F\n;!;note  \n;---\n")
	protectedChanged := []byte("@F\n;!; note\n;--\n")
	if err := checkSourcePreserved(protected, protectedChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a protected comment body change")
	}
	alias := []byte("@F\n;!; [[ALIAS  X]]\n")
	aliasChanged := []byte("@F\n;!; [[ALIAS X]]\n")
	if err := checkSourcePreserved(alias, aliasChanged); err == nil {
		t.Fatal("checkSourcePreserved() accepted a marked alias comment change")
	}
}

func TestCheckSourcePreservedDirectSTRFORMLiteral(t *testing.T) {
	original := []byte("@F\nSTRFORM  \"x { 1+2 }\"\n")
	formatted := []byte("@F\n    STRFORM \"x {1 + 2}\"\n")
	if err := checkSourcePreservedDialect(original, formatted, format.CommonDialect); err != nil {
		t.Fatalf("direct STRFORM literal: %v", err)
	}
	changed := []byte("@F\n    STRFORM \"changed {1 + 2}\"\n")
	if err := checkSourcePreservedDialect(original, changed, format.CommonDialect); err == nil {
		t.Fatal("accepted a direct STRFORM literal mutation")
	}
	for _, source := range []string{
		`STRFORM "x \\{ 1+2 \\}"`,
		`STRFORM "x { 1+2 }" + CSTR`,
		`STRFORM ;!; "x { 1+2 }"`,
		`STRFORM "x [[ALIAS]] { 1+2 }"`,
		`RETURN STRFORM("x { 1+2 }")`,
	} {
		before := []byte("@F\n" + source + "\n")
		after := bytes.Replace(before, []byte("1+2"), []byte("1 + 2"), 1)
		if err := checkSourcePreservedDialect(before, after, format.CommonDialect); err == nil {
			t.Fatalf("accepted an opaque STRFORM literal edit: %q", source)
		}
	}

	separator := " "
	continued := []byte("@F\n{\nSTRFORM \"x { 1+2 }\"\n}\n")
	result := format.FormatWithOptions(continued, format.ERB, format.Options{ContinuationSeparator: &separator})
	if err := checkSourcePreservedOptions(continued, result.Output, sourcePreservationOptions{dialect: format.CommonDialect, continuationSeparator: &separator}); err != nil {
		t.Fatalf("continued direct STRFORM literal: %v\noutput=%q", err, result.Output)
	}

	fullwidth := []byte("@F\nSTRFORM　\"x { 1+2 }\"\n")
	fullwidthResult := format.FormatWithOptions(fullwidth, format.ERB, format.Options{AllowFullwidthSpace: true})
	if err := checkSourcePreservedOptions(fullwidth, fullwidthResult.Output, sourcePreservationOptions{dialect: format.CommonDialect, allowFullwidthSpace: true}); err != nil {
		t.Fatalf("fullwidth direct STRFORM literal: %v\noutput=%q", err, fullwidthResult.Output)
	}
	for _, test := range []struct {
		name, source, output string
	}{
		{"dynamic", "@F\nSTRFORM　CSTR\n", "@F\n    STRFORM CSTR\n"},
		{"concatenated", "@F\nSTRFORM　\"x { 1+2 }\"　+　CSTR\n", "@F\n    STRFORM \"x { 1+2 }\" + CSTR\n"},
		{"explicit form", "@F\nSTRFORM　@\"x { 1+2 }\"\n", "@F\n    STRFORM @\"x {1 + 2}\"\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := format.FormatWithOptions([]byte(test.source), format.ERB, format.Options{AllowFullwidthSpace: true})
			if !bytes.Equal(result.Output, []byte(test.output)) {
				t.Fatalf("output=%q want=%q diagnostics=%+v", result.Output, test.output, result.Diagnostics)
			}
			if err := checkSourcePreservedOptions([]byte(test.source), result.Output, sourcePreservationOptions{dialect: format.CommonDialect, allowFullwidthSpace: true}); err != nil {
				t.Fatalf("preservation: %v", err)
			}
		})
	}
}

func TestCheckSourcePreservedDialectRestrictedCommands(t *testing.T) {
	original := []byte("@F\nCALLSHARP A+B\nFORCE_QUIT\nFORCE_QUIT_AND_RESTART\nQUIT_AND_RESTART\nSKIPLOG A+B\nTRYCALLF A+B\nTRYCALLFORMF F(A+B)\nOUTPUTLOG A+B\n")
	emee := []byte("@F\nCALLSHARP A+B\nFORCE_QUIT\nFORCE_QUIT_AND_RESTART\nQUIT_AND_RESTART\nSKIPLOG A + B\nTRYCALLF A+B\nTRYCALLFORMF F(A + B)\nOUTPUTLOG A + B\n")
	if err := checkSourcePreservedDialect(original, emee, format.EMEE); err != nil {
		t.Fatalf("EMEE dialect profiles: %v", err)
	}
	for _, dialect := range []format.Dialect{format.CommonDialect, format.Emuera1824} {
		if err := checkSourcePreservedDialect(original, emee, dialect); err == nil {
			t.Fatalf("%v accepted unavailable command edits", dialect)
		}
	}
	common := []byte("@F\nCALLSHARP = A+B\nFORCE_QUIT = A+B\nSKIPLOG = A+B\nTRYCALLF = A+B\nTRYCALLFORMF = A+B\n")
	assignment := []byte("@F\nCALLSHARP =A+B\nFORCE_QUIT =A+B\nSKIPLOG =A+B\nTRYCALLF =A+B\nTRYCALLFORMF =A+B\n")
	for _, dialect := range []format.Dialect{format.CommonDialect, format.Emuera1824, format.EMEE} {
		if err := checkSourcePreservedDialect(common, assignment, dialect); err != nil {
			t.Fatalf("%v implicit assignment profile: %v", dialect, err)
		}
	}
	lower := []byte("@F\ncallsharp = A+B\nforce_quit = A+B\nskiplog = A+B\n")
	lowerFormatted := []byte("@F\ncallsharp =A+B\nforce_quit =A+B\nskiplog =A+B\n")
	for _, dialect := range []format.Dialect{format.CommonDialect, format.Emuera1824, format.EMEE} {
		if err := checkSourcePreservedDialect(lower, lowerFormatted, dialect); err != nil {
			t.Fatalf("%v lowercase implicit assignment profile: %v", dialect, err)
		}
	}
}

func TestCheckSourcePreservedGraphicsCallLiterals(t *testing.T) {
	original := []byte("@F\nPRINT_SPACE STRLENS(\"abc\")    px\nPRINT_RECT STRLENS(@\"{A+B}\"), 1, 2, 3\n")
	formatted := []byte("@F\nPRINT_SPACE STRLENS(\"abc\") px\nPRINT_RECT STRLENS(@\"{A + B}\"), 1, 2, 3\n")
	if err := checkSourcePreservedDialect(original, formatted, format.EMEE); err != nil {
		t.Fatalf("nested graphics call literals: %v", err)
	}
	topLevel := []byte("@F\nPRINT_SPACE \"a\"+\"b\"\n")
	topLevelChanged := []byte("@F\nPRINT_SPACE \"a\" + \"b\"\n")
	if err := checkSourcePreservedDialect(topLevel, topLevelChanged, format.CommonDialect); err == nil {
		t.Fatal("accepted a string expression as a base numeric field")
	}
	invalidUnit := []byte("@F\nPRINT_SPACE 10px\n")
	invalidUnitChanged := []byte("@F\nPRINT_SPACE 10 px\n")
	if err := checkSourcePreservedDialect(invalidUnit, invalidUnitChanged, format.EMEE); err == nil {
		t.Fatal("accepted an invalid glued graphics unit")
	}
}

func TestCorpusVerifierSeparatesModuloFromFormIslands(t *testing.T) {
	expression := []byte("A%1, B%2, C%3, D%4")
	if got := topLevelCommas(expression); len(got) != 3 {
		t.Fatalf("expression commas = %v, want three separators", got)
	}
	form := []byte("%F(A,B)%, C")
	if got := formTopLevelCommas(form); len(got) != 1 {
		t.Fatalf("FORM commas = %v, want one separator", got)
	}

	graphics := []byte("@F\nPRINT_RECT A%1, B%2, C%3, D%4\n")
	graphicsFormatted := []byte("@F\nPRINT_RECT A % 1, B % 2, C % 3, D % 4\n")
	if err := checkSourcePreservedDialect(graphics, graphicsFormatted, format.EMEE); err != nil {
		t.Fatalf("PRINT_RECT modulo expressions: %v", err)
	}

	tooltip := []byte("@F\nTOOLTIP_SETCOLOR A%1, B%2\n")
	tooltipFormatted := []byte("@F\nTOOLTIP_SETCOLOR A % 1, B % 2\n")
	if err := checkSourcePreservedDialect(tooltip, tooltipFormatted, format.EMEE); err != nil {
		t.Fatalf("TOOLTIP_SETCOLOR modulo expressions: %v", err)
	}
}

func TestCorpusVerifierRecognizesProvenNumericImageFields(t *testing.T) {
	modulo := []byte("@F\nPRINT_IMG \"x\", \"y\", A%1, B%2, C%3\n")
	moduloFormatted := []byte("@F\nPRINT_IMG \"x\", \"y\", A % 1, B % 2, C % 3\n")
	if err := checkSourcePreservedDialect(modulo, moduloFormatted, format.EMEE); err != nil {
		t.Fatalf("PRINT_IMG modulo fields: %v", err)
	}

	known := []byte("@F\nPRINT_IMG \"x\", \"y\", A+1\n")
	knownFormatted := []byte("@F\nPRINT_IMG \"x\", \"y\", A + 1\n")
	if err := checkSourcePreservedDialect(known, knownFormatted, format.EMEE); err != nil {
		t.Fatalf("PRINT_IMG builtin numeric field: %v", err)
	}
	for _, name := range []string{"LOCAL", "RAND", "CDFLAG"} {
		original := []byte("@F\nPRINT_IMG \"x\", \"y\", " + name + "+1\n")
		formatted := []byte("@F\nPRINT_IMG \"x\", \"y\", " + name + " + 1\n")
		if err := checkSourcePreservedDialect(original, formatted, format.EMEE); err != nil {
			t.Fatalf("PRINT_IMG %s numeric field: %v", name, err)
		}
	}

	unknown := []byte("@F\nPRINT_IMG \"x\", \"y\", NAME+1\n")
	unknownFormatted := []byte("@F\nPRINT_IMG \"x\", \"y\", NAME + 1\n")
	if err := checkSourcePreservedDialect(unknown, unknownFormatted, format.EMEE); err == nil {
		t.Fatal("accepted an unresolved string-valued image field")
	}
	for _, source := range []string{"F(A)", "F (A)", "F@FUNC"} {
		if !graphicsNumericUnknown([]byte(source)) {
			t.Fatalf("classified unresolved call/reference %q as numeric", source)
		}
	}
}
