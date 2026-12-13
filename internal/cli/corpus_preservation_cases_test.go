package cli

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/prepaser/erafmt/internal/format"
)

func TestCheckSourcePreservedContinuationOptions(t *testing.T) {
	separator := " "
	options := sourcePreservationOptions{dialect: format.CommonDialect, continuationSeparator: &separator}
	original := []byte("@F\n{\n;OriginalString : HTML_HEART(, COLOR2_K39(\"PINK\")) \n}\n")
	result := format.FormatWithOptions(original, format.ERB, format.Options{ContinuationSeparator: &separator})
	if err := checkSourcePreservedOptions(original, result.Output, options); err != nil {
		t.Fatalf("explicit continuation verification: %v\noutput=%q", err, result.Output)
	}
	if err := checkSourcePreserved(original, result.Output); err == nil {
		t.Fatal("default byte-sensitive verification accepted continuation comment layout")
	}
}

func TestCheckSourcePreservedContinuationMutations(t *testing.T) {
	separator := " "
	options := sourcePreservationOptions{dialect: format.EMEE, continuationSeparator: &separator}
	original := []byte("@F\n{\nPRINTFORM prefix { A +\nB } \\\"quoted text\\\" tail\n}\n")
	formatted := []byte("@F\n    {\nPRINTFORM prefix { A+\nB } \\\"quoted text\\\" tail\n    }\n")
	if err := checkSourcePreservedOptions(original, formatted, options); err != nil {
		t.Fatalf("valid FORM expression spacing: %v", err)
	}
	tests := []struct {
		name string
		out  string
	}{
		{
			name: "quoted FORM literal",
			out:  "@F\n    {\nPRINTFORM prefix { A+\nB } \\\"changed text\\\" tail\n    }\n",
		},
		{
			name: "FORM literal whitespace",
			out:  "@F\n    {\nPRINTFORM prefix { A+\nB } \\\"quoted  text\\\" tail\n    }\n",
		},
		{
			name: "executable marker",
			out:  "@F\n    {\nPRINTFORM prefix { A+\nB } \\\"quoted text\\\" tail ;!;changed\n    }\n",
		},
		{
			name: "protected row",
			out:  "@F\n    {\nPRINTFORM prefix { A+\nB } \\\"quoted text\\\" tail\n; [changed protected row]\n    }\n",
		},
		{
			name: "tokens moved between rows",
			out:  "@F\n    {\nPRINTFORM prefix { A+B } \\\"quoted\ntext\\\" tail\n    }\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := checkSourcePreservedOptions(original, []byte(tt.out), options); err == nil {
				t.Fatal("continuation mutation was accepted")
			}
		})
	}
}

func TestCheckSourcePreservedCorpusCommandArity(t *testing.T) {
	for _, test := range []struct {
		name, original, formatted string
	}{
		{"setfont suffix", "@F\nSETFONT \"font\", 1+2\n", "@F\n    SETFONT \"font\", 1+2\n"},
		{"fontstyle suffix", "@F\nFONTSTYLE 1+2, 3+4\n", "@F\n    FONTSTYLE 1+2, 3+4\n"},
		{"loaddata suffix", "@F\nLOADDATA 1+2, 3+4\n", "@F\n    LOADDATA 1+2, 3+4\n"},
		{"html print suffix", "@F\nHTML_PRINT \"x\", 1+2, 3+4\n", "@F\n    HTML_PRINT \"x\", 1+2, 3+4\n"},
		{"print per line suffix", "@F\nPRINTCPERLINE RESULTS, 1+2\n", "@F\n    PRINTCPERLINE RESULTS, 1+2\n"},
		{"twait suffix", "@F\nTWAIT 1+2, 3+4, 5+6\n", "@F\n    TWAIT 1+2, 3+4, 5+6\n"},
		{"swapchara suffix", "@F\nSWAPCHARA 1+2, 3+4, 5+6\n", "@F\n    SWAPCHARA 1+2, 3+4, 5+6\n"},
		{"arrayremove suffix", "@F\nARRAYREMOVE RESULTS, 1+2, 3+4, 5+6\n", "@F\n    ARRAYREMOVE RESULTS, 1+2, 3+4, 5+6\n"},
		{"arrayshift suffix", "@F\nARRAYSHIFT RESULTS, 1+2, 3+4, 5+6, 7+8, 9+10\n", "@F\n    ARRAYSHIFT RESULTS, 1+2, 3+4, 5+6, 7+8, 9+10\n"},
		{"arraycopy suffix", "@F\nARRAYCOPY \"x\", \"y\", \"z\"\n", "@F\n    ARRAYCOPY \"x\", \"y\", \"z\"\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := checkSourcePreserved([]byte(test.original), []byte(test.formatted)); err != nil {
				t.Fatalf("valid ignored suffix: %v", err)
			}
			changed := strings.Replace(test.formatted, "3+4", "3+5", 1)
			if changed == test.formatted {
				changed = strings.Replace(test.formatted, "1+2", "1+3", 1)
			}
			if changed == test.formatted {
				changed = strings.Replace(test.formatted, `"z"`, `"q"`, 1)
			}
			if err := checkSourcePreserved([]byte(test.original), []byte(changed)); err == nil {
				t.Fatal("accepted ignored suffix mutation")
			}
		})
	}

	for _, test := range []struct {
		name, original, formatted string
	}{
		{"twait terminal comma", "@F\nTWAIT 1+2,3+4,\n", "@F\n    TWAIT 1 + 2, 3 + 4,\n"},
		{"arrayshift terminal comma", "@F\nARRAYSHIFT RESULTS,1+2,3+4,\n", "@F\n    ARRAYSHIFT RESULTS, 1 + 2, 3 + 4,\n"},
		{"graphics terminal comma", "@F\nPRINT_RECT 1+2,3,4,5,\n", "@F\n    PRINT_RECT 1 + 2, 3, 4, 5,\n"},
		{"structured terminal comma", "@F\nTOOLTIP_SETCOLOR 1+2,3+4,\n", "@F\n    TOOLTIP_SETCOLOR 1 + 2, 3 + 4,\n"},
		{"times terminal comma", "@F\nTIMES RESULT,1.5,\n", "@F\n    TIMES RESULT, 1.5,\n"},
		{"split terminal comma", "@F\nSPLIT \"x\",\",\",RESULTS,\n", "@F\n    SPLIT \"x\", \",\", RESULTS,\n"},
		{"variable terminal comma", "@F\nPRINTDATA RESULT,\n", "@F\n    PRINTDATA RESULT,\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := checkSourcePreserved([]byte(test.original), []byte(test.formatted)); err != nil {
				t.Fatalf("terminal comma: %v", err)
			}
		})
	}

	invalid := []byte("@F\nFONTSTYLE 1+2,3+4,5+6\n")
	invalidChanged := []byte("@F\n    FONTSTYLE 1 + 2, 3 + 5, 5 + 6\n")
	if err := checkSourcePreserved(invalid, invalidChanged); err == nil {
		t.Fatal("accepted invalid-shape expression edits")
	}
	for _, test := range []struct {
		name, original, formatted string
		dialect                   format.Dialect
	}{
		{"numeric field with string value", "@F\nFONTSTYLE \"x\"+\"y\"\n", "@F\n    FONTSTYLE \"x\" + \"y\"\n", format.CommonDialect},
		{"numeric field with string builtin", "@F\nFONTSTYLE CSTR+CSTR\n", "@F\n    FONTSTYLE CSTR + CSTR\n", format.CommonDialect},
		{"numeric field with parenthesized string", "@F\nFONTSTYLE (CSTR)\n", "@F\n    FONTSTYLE ( CSTR )\n", format.CommonDialect},
		{"string field with numeric value", "@F\nPLAYSOUND 1+2,3+4\n", "@F\n    PLAYSOUND 1 + 2, 3 + 4\n", format.EMEE},
		{"SAVEVAR literal destination", "@F\nSAVEVAR \"f\",\"m\",1+2\n", "@F\n    SAVEVAR \"f\", \"m\", 1 + 2\n", format.CommonDialect},
		{"SAVEVAR read-only destination", "@F\nSAVEVAR \"f\",\"m\",ITEMPRICE\n", "@F\n    SAVEVAR \"f\", \"m\", ITEMPRICE\n", format.CommonDialect},
		{"SAVEVAR character destination", "@F\nSAVEVAR \"f\",\"m\",CSTR\n", "@F\n    SAVEVAR \"f\", \"m\", CSTR\n", format.CommonDialect},
		{"SAVEVAR duplicate destination", "@F\nSAVEVAR \"f\",\"m\",RESULT,RESULT\n", "@F\n    SAVEVAR \"f\", \"m\", RESULT, RESULT\n", format.CommonDialect},
		{"SAVEVAR parenthesized read-only", "@F\nSAVEVAR \"f\",\"m\",(ITEMPRICE)\n", "@F\n    SAVEVAR \"f\", \"m\", (ITEMPRICE)\n", format.CommonDialect},
		{"SAVEVAR parenthesized character", "@F\nSAVEVAR \"f\",\"m\",(CSTR)\n", "@F\n    SAVEVAR \"f\", \"m\", (CSTR)\n", format.CommonDialect},
		{"SAVEVAR parenthesized duplicate", "@F\nSAVEVAR \"f\",\"m\",(RESULT),RESULT\n", "@F\n    SAVEVAR \"f\", \"m\", (RESULT), RESULT\n", format.CommonDialect},
		{"SAVEVAR unary string destination", "@F\nSAVEVAR \"f\",\"m\",+RESULTS\n", "@F\n    SAVEVAR \"f\", \"m\", +RESULTS\n", format.CommonDialect},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := checkSourcePreservedDialect([]byte(test.original), []byte(test.formatted), test.dialect); err == nil {
				t.Fatal("accepted invalid typed field edits")
			}
		})
	}
	if err := checkSourcePreserved([]byte("@F\nPRINTDATA ,\n"), []byte("@F\nPRINTDATA\n")); err == nil {
		t.Fatal("accepted removal of a sole empty field")
	}
	for _, test := range []struct{ name, original, formatted string }{
		{"lowercase numeric", "@F\nFONTSTYLE cstr+cstr\n", "@F\n    FONTSTYLE cstr + cstr\n"},
		{"lowercase string", "@F\nSETFONT itemprice+itemprice\n", "@F\n    SETFONT itemprice + itemprice\n"},
		{"lowercase SAVEVAR", "@F\nSAVEVAR \"f\",\"m\",itemprice\n", "@F\n    SAVEVAR \"f\", \"m\", itemprice\n"},
		{"parenthesized SAVEVAR", "@F\nSAVEVAR \"f\",\"m\",(RESULT)\n", "@F\n    SAVEVAR \"f\", \"m\", (RESULT)\n"},
		{"unary SAVEVAR", "@F\nSAVEVAR \"f\",\"m\",+RESULT\n", "@F\n    SAVEVAR \"f\", \"m\", +RESULT\n"},
		{"unary parenthesized SAVEVAR", "@F\nSAVEVAR \"f\",\"m\",+(RESULT)\n", "@F\n    SAVEVAR \"f\", \"m\", +(RESULT)\n"},
		{"marked SAVEVAR", "@F\nSAVEVAR \"f\",\"m\",;!;RESULT\n", "@F\n    SAVEVAR \"f\", \"m\",;!;RESULT\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := checkSourcePreserved([]byte(test.original), []byte(test.formatted)); err != nil {
				t.Fatalf("valid case-sensitive or parenthesized field: %v", err)
			}
		})
	}
}

func TestCheckSourcePreservedCorpusUnsupportedPreprocessor(t *testing.T) {
	known := []byte("@F\n[IF   FEATURE]\nRETURN 1+2\n[ENDIF]\n")
	knownFormatted := []byte("@F\n[IF FEATURE]\n    RETURN 1 + 2\n[ENDIF]\n")
	if err := checkSourcePreserved(known, knownFormatted); err != nil {
		t.Fatalf("known preprocessor spacing: %v", err)
	}
	unknown := []byte("@F\n[FUTURE   FEATURE]\nRETURN 1+2\n")
	unknownChanged := []byte("@F\n[FUTURE FEATURE]\nRETURN 1 + 2\n")
	if err := checkSourcePreserved(unknown, unknownChanged); err == nil {
		t.Fatal("accepted unsupported preprocessor spacing mutation")
	}
	unknownIndented := []byte("@F\n    [FUTURE   FEATURE]\nRETURN 1+2\n")
	if err := checkSourcePreserved(unknown, unknownIndented); err == nil {
		t.Fatal("accepted unsupported preprocessor indentation mutation")
	}
	separator := " "
	continued := []byte("@F\n{\n[FUTURE   FEATURE]\n}\n")
	continuedChanged := []byte("@F\n    {\n[FUTURE FEATURE]\n    }\n")
	if err := checkSourcePreservedOptions(continued, continuedChanged, sourcePreservationOptions{continuationSeparator: &separator}); err == nil {
		t.Fatal("accepted unsupported continuation preprocessor mutation")
	}
	comment := []byte("@F\n[IF　FEATURE] ; keep　text\n[ENDIF]\n")
	commentFormatted := []byte("@F\n[IF FEATURE]; keep　text\n[ENDIF]\n")
	options := sourcePreservationOptions{allowFullwidthSpace: true}
	if err := checkSourcePreservedOptions(comment, commentFormatted, options); err != nil {
		t.Fatalf("known preprocessor comment spacing: %v", err)
	}
	commentChanged := bytes.Replace(commentFormatted, []byte("keep　text"), []byte("keep text"), 1)
	if err := checkSourcePreservedOptions(comment, commentChanged, options); err == nil {
		t.Fatal("accepted preprocessor comment payload mutation")
	}
}

func TestCheckSourcePreservedCorpusSpecialPayloads(t *testing.T) {
	printV := []byte("@F\nPRINTV A+B,'raw\\,  ',C+D\n")
	printVFormatted := []byte("@F\n    PRINTV A + B, 'raw\\,  ', C + D\n")
	if err := checkSourcePreserved(printV, printVFormatted); err != nil {
		t.Fatalf("PRINTV raw plus expression: %v", err)
	}
	printVChanged := []byte("@F\n    PRINTV A + B, 'raw\\, ', C + D\n")
	if err := checkSourcePreserved(printV, printVChanged); err == nil {
		t.Fatal("accepted PRINTV apostrophe atom mutation")
	}

	separator := " "
	inputs := []byte("@F\n{\nINPUTS raw {A+\n1}, 1+0, 2\n}\n")
	result := format.FormatWithOptions(inputs, format.ERB, format.Options{Dialect: format.EMEE, ContinuationSeparator: &separator})
	if err := checkSourcePreservedOptions(inputs, result.Output, sourcePreservationOptions{dialect: format.EMEE, continuationSeparator: &separator}); err != nil {
		t.Fatalf("INPUTS continuation: %v\noutput=%q", err, result.Output)
	}

	for _, test := range []struct{ original, formatted string }{
		{"@F\nPRINT_SPACE (1+2)px\n", "@F\n    PRINT_SPACE (1 + 2) px\n"},
		{"@F\nPRINT_SPACE LOCAL@FUNC:0 px\n", "@F\n    PRINT_SPACE LOCAL@FUNC:0 px\n"},
	} {
		if err := checkSourcePreservedDialect([]byte(test.original), []byte(test.formatted), format.EMEE); err != nil {
			t.Fatalf("glued pixel unit: %v", err)
		}
	}
	invalidUnit := []byte("@F\nPRINT_SPACE 1px\n")
	invalidUnitChanged := []byte("@F\n    PRINT_SPACE 1 px\n")
	if err := checkSourcePreservedDialect(invalidUnit, invalidUnitChanged, format.EMEE); err == nil {
		t.Fatal("accepted invalid glued pixel unit repair")
	}

	for _, continued := range []bool{false, true} {
		source := []byte("@F\nINPUTS　\"prompt　text\",　A　+　B\n")
		options := sourcePreservationOptions{dialect: format.EMEE, allowFullwidthSpace: true}
		formatOptions := format.Options{Dialect: format.EMEE, AllowFullwidthSpace: true}
		if continued {
			source = []byte("@F\n{\nINPUTS　\"prompt　text\",　A　+\nB\n}\n")
			options.continuationSeparator = &separator
			formatOptions.ContinuationSeparator = &separator
		}
		result := format.FormatWithOptions(source, format.ERB, formatOptions)
		if err := checkSourcePreservedOptions(source, result.Output, options); err != nil {
			t.Fatalf("INPUTS continued=%v: %v\noutput=%q", continued, err, result.Output)
		}
		commandGap := bytes.Replace(result.Output, []byte("INPUTS　"), []byte("INPUTS "), 1)
		if err := checkSourcePreservedOptions(source, commandGap, options); err != nil {
			t.Fatalf("INPUTS command separator continued=%v: %v\noutput=%q", continued, err, commandGap)
		}
		mutated := bytes.Replace(result.Output, []byte("prompt　text"), []byte("prompt text"), 1)
		if bytes.Equal(mutated, result.Output) {
			t.Fatalf("INPUTS prompt mutation was not applied: %q", result.Output)
		}
		if err := checkSourcePreservedOptions(source, mutated, options); err == nil {
			t.Fatalf("accepted INPUTS prompt mutation, continued=%v: %q", continued, mutated)
		}
	}

	for _, continued := range []bool{false, true} {
		source := []byte("@F\nPRINTV　'raw'　text,A　+　1\n")
		options := sourcePreservationOptions{dialect: format.CommonDialect, allowFullwidthSpace: true}
		formatOptions := format.Options{AllowFullwidthSpace: true}
		if continued {
			source = []byte("@F\n{\nPRINTV　'raw'　text,A　+\n1\n}\n")
			options.continuationSeparator = &separator
			formatOptions.ContinuationSeparator = &separator
		}
		result := format.FormatWithOptions(source, format.ERB, formatOptions)
		if err := checkSourcePreservedOptions(source, result.Output, options); err != nil {
			t.Fatalf("PRINTV raw atom continued=%v: %v\noutput=%q", continued, err, result.Output)
		}
		mutated := bytes.Replace(result.Output, []byte("'raw'　text"), []byte("'raw' text"), 1)
		if bytes.Equal(mutated, result.Output) {
			t.Fatalf("PRINTV raw atom mutation was not applied: %q", result.Output)
		}
		if err := checkSourcePreservedOptions(source, mutated, options); err == nil {
			t.Fatalf("accepted PRINTV raw atom mutation, continued=%v: %q", continued, mutated)
		}
	}

	rawExpression := []byte("@F\nPRINTV　'raw,A　+　B\n")
	rawExpressionOptions := sourcePreservationOptions{dialect: format.CommonDialect, allowFullwidthSpace: true}
	rawExpressionResult := format.FormatWithOptions(rawExpression, format.ERB, format.Options{AllowFullwidthSpace: true})
	if err := checkSourcePreservedOptions(rawExpression, rawExpressionResult.Output, rawExpressionOptions); err != nil {
		t.Fatalf("PRINTV raw plus expression: %v\noutput=%q", err, rawExpressionResult.Output)
	}
}

func TestCheckSourcePreservedCorpusFullwidthOpaqueSuffixes(t *testing.T) {
	separator := " "
	graphics := []struct {
		command, tail string
	}{
		{"PRINT_RECT", "1,2,3,4,5　suffix"},
		{"PRINT_IMG", `"x",1,2,3,4,5,6　suffix`},
		{"PRINT_SPACE", "1,2　suffix"},
	}
	for _, continued := range []bool{false, true} {
		for _, test := range graphics {
			t.Run(fmt.Sprintf("graphics/%s/continued=%v", test.command, continued), func(t *testing.T) {
				source := []byte("@F\n" + test.command + "　" + test.tail + "\n")
				options := sourcePreservationOptions{dialect: format.EMEE, allowFullwidthSpace: true}
				formatOptions := format.Options{Dialect: format.EMEE, AllowFullwidthSpace: true}
				if continued {
					source = []byte("@F\n{\n" + test.command + "　" + test.tail + "\n}\n")
					options.continuationSeparator = &separator
					formatOptions.ContinuationSeparator = &separator
				}
				result := format.FormatWithOptions(source, format.ERB, formatOptions)
				if err := checkSourcePreservedOptions(source, result.Output, options); err != nil {
					t.Fatalf("opaque graphics suffix: %v\noutput=%q", err, result.Output)
				}
				mutated := bytes.Replace(result.Output, []byte("　suffix"), []byte(" suffix"), 1)
				if bytes.Equal(mutated, result.Output) {
					t.Fatalf("graphics suffix mutation was not applied: %q", result.Output)
				}
				if err := checkSourcePreservedOptions(source, mutated, options); err == nil {
					t.Fatal("accepted graphics overflow suffix mutation")
				}
			})
		}
	}
	typed := sourcePreservationOptions{dialect: format.EMEE, allowFullwidthSpace: true}
	invalidTyped := []byte("@F\nPLAYSOUND 1　+　2,3\n")
	invalidTypedChanged := []byte("@F\nPLAYSOUND 1 + 2,3\n")
	if err := checkSourcePreservedOptions(invalidTyped, invalidTypedChanged, typed); err == nil {
		t.Fatal("accepted fullwidth edits in an invalid typed field")
	}

	fixed := []struct {
		command, valid, overflow string
	}{
		{"SETFONT", `"font"`, `"font",1　ignored`},
		{"FONTSTYLE", "1　+　2", "1,2　ignored"},
		{"LOADDATA", "1　+　2", "1,2　ignored"},
		{"HTML_PRINT", `"html",1　+　2`, `"html",1,2　ignored`},
		{"PRINTCPERLINE", "RESULTS", "RESULTS,1　ignored"},
		{"TWAIT", "1　+　2,3　+　4", "1,2,3　ignored"},
		{"SWAPCHARA", "1　+　2,3　+　4", "1,2,3　ignored"},
		{"ARRAYREMOVE", "RESULTS,1　+　2,3　+　4", "RESULTS,1,2,3　ignored"},
		{"ARRAYSHIFT", "RESULTS,1　+　2,3　+　4", "RESULTS,1,2,3,4,5,6　ignored"},
		{"ARRAYCOPY", `"x","y"`, `"x","y","z"　ignored`},
	}
	for _, continued := range []bool{false, true} {
		for _, test := range fixed {
			t.Run(fmt.Sprintf("fixed/%s/continued=%v", test.command, continued), func(t *testing.T) {
				options := sourcePreservationOptions{dialect: format.CommonDialect, allowFullwidthSpace: true}
				formatOptions := format.Options{Dialect: format.CommonDialect, AllowFullwidthSpace: true}
				validSource := []byte("@F\n" + test.command + "　" + test.valid + "\n")
				if continued {
					validSource = []byte("@F\n{\n" + test.command + "　" + test.valid + "\n}\n")
					options.continuationSeparator = &separator
					formatOptions.ContinuationSeparator = &separator
				}
				validResult := format.FormatWithOptions(validSource, format.ERB, formatOptions)
				if err := checkSourcePreservedOptions(validSource, validResult.Output, options); err != nil {
					t.Fatalf("valid prefix normalization: %v\noutput=%q", err, validResult.Output)
				}

				overflowSource := []byte("@F\n" + test.command + "　" + test.overflow + "\n")
				if continued {
					overflowSource = []byte("@F\n{\n" + test.command + "　" + test.overflow + "\n}\n")
				}
				overflowResult := format.FormatWithOptions(overflowSource, format.ERB, formatOptions)
				if err := checkSourcePreservedOptions(overflowSource, overflowResult.Output, options); err != nil {
					t.Fatalf("overflow suffix: %v\noutput=%q", err, overflowResult.Output)
				}
				mutated := bytes.Replace(overflowResult.Output, []byte("　ignored"), []byte(" ignored"), 1)
				if bytes.Equal(mutated, overflowResult.Output) {
					t.Fatalf("fixed suffix mutation was not applied: %q", overflowResult.Output)
				}
				if err := checkSourcePreservedOptions(overflowSource, mutated, options); err == nil {
					t.Fatal("accepted fixed-arity overflow suffix mutation")
				}
			})
		}
	}
}

func TestCheckSourcePreservedRetainsUnknownIndent(t *testing.T) {
	original := []byte("@F\nCUSTOM foo\n")
	formatted := []byte("@F\n    CUSTOM foo\n")
	if err := checkSourcePreserved(original, formatted); err == nil {
		t.Fatal("unknown statement indentation mutation was accepted")
	}
}
