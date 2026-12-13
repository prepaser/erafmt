package cli

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/prepaser/erafmt/internal/format"
)

func stripMarkers(head []byte) (markers, rest []byte) {
	for {
		head = bytes.TrimLeft(head, " \t")
		if len(head) < 3 || (string(head[:3]) != ";!;" && string(head[:3]) != ";#;" && string(head[:3]) != ";^;") {
			return markers, head
		}
		markers = append(markers, head[:3]...)
		head = head[3:]
	}
}

func firstWord(src []byte) ([]byte, int) {
	if len(src) == 0 || !isCommandWordStart(src[0]) {
		return nil, 0
	}
	i := 1
	for i < len(src) && isCommandWordByte(src[i]) {
		i++
	}
	return src[:i], i
}

func isCommandWordStart(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b == '_'
}

func isCommandWordByte(b byte) bool {
	return isCommandWordStart(b) || b >= '0' && b <= '9'
}

func isDefineDirective(src []byte) bool {
	if len(src) < len("#DEFINE") || !strings.EqualFold(string(src[:len("#DEFINE")]), "#DEFINE") {
		return false
	}
	return len(src) == len("#DEFINE") || !isFingerprintWord(src[len("#DEFINE")])
}

func corpusKnownSharpDeclaration(src []byte) bool {
	name, _ := corpusSharpDeclarationName(src)
	switch name {
	case "DIM", "DIMS", "FUNCTION", "FUNCTIONS", "LATER", "LOCALSIZE", "LOCALSSIZE", "ONLY", "PRI", "SINGLE":
		return true
	default:
		return false
	}
}

func corpusSharpDeclarationName(src []byte) (string, int) {
	if len(src) == 0 || src[0] != '#' {
		return "", -1
	}
	if len(src) == 1 {
		return "", 1
	}
	end := 1
	for end < len(src) {
		if src[end] == ' ' || src[end] == '\t' || bytes.HasPrefix(src[end:], []byte("\u3000")) || strings.ContainsRune(".+-*/%=!<>|&^~#?)},:({[$'\"@;", rune(src[end])) {
			break
		}
		_, size := utf8.DecodeRune(src[end:])
		if size == 0 {
			return "", -1
		}
		end += size
	}
	return strings.ToUpper(string(src[1:end])), end
}

func corpusUnknownSharpNeedsExact(src []byte) bool {
	name, end := corpusSharpDeclarationName(src)
	if end < 0 {
		return true
	}
	for _, known := range []string{"DIM", "DIMS", "FUNCTION", "FUNCTIONS", "LATER", "LOCALSIZE", "LOCALSSIZE", "ONLY", "PRI", "SINGLE"} {
		if strings.HasPrefix(name, known) && name != known {
			return true
		}
	}
	tail := trimGrammarSpace(src[end:], true)
	if len(tail) == 0 {
		return false
	}
	if tail[0] == ';' {
		return corpusProtectedComment(tail)
	}
	return len(tail) != 0 && strings.ContainsRune(".+-*/%=!<>|&^~#?)},:({[$'\"@;", rune(tail[0]))
}

func defineFingerprint(src []byte) []byte {
	wordEnd := len("#DEFINE")
	nameStart := wordEnd
	for nameStart < len(src) && (src[nameStart] == ' ' || src[nameStart] == '\t') {
		nameStart++
	}
	nameEnd := nameStart
	for nameEnd < len(src) && isFingerprintWord(src[nameEnd]) {
		nameEnd++
	}
	if nameStart == wordEnd || nameEnd == nameStart || nameEnd < len(src) && src[nameEnd] != ' ' && src[nameEnd] != '\t' {
		return append([]byte(nil), src...)
	}
	bodyStart := nameEnd
	for bodyStart < len(src) && (src[bodyStart] == ' ' || src[bodyStart] == '\t') {
		bodyStart++
	}
	if bodyStart == len(src) {
		bodyStart = nameEnd
	}
	out := append([]byte(nil), src[:wordEnd]...)
	out = append(out, 0)
	out = append(out, src[nameStart:nameEnd]...)
	out = append(out, 0)
	return append(out, src[bodyStart:]...)
}

func statementFingerprintDialect(command string, word, tail []byte, dialect format.Dialect) (string, []byte) {
	if corpusDialectRestrictedCommand(command) && dialect != format.EMEE {
		return "unknown", append(append([]byte(nil), word...), tail...)
	}
	if isNoArgCommandDialect(command, dialect) {
		return "void", joinFingerprint(word, noArgFingerprint(tail))
	}
	if command == "SAVEVAR" {
		return "expression", joinFingerprint(word, saveVarFingerprint(tail, dialect, false))
	}
	if isFormCallCommand(command) {
		return "form-call", joinFingerprint(word, formCallFingerprintDialect(tail, dialect))
	}
	if isPlainCallCommand(command) {
		return "expression", joinFingerprint(word, plainCallFingerprintDialect(tail, dialect))
	}
	if command == "STRFORM" {
		if fingerprint, ok := directSTRFORMLiteralFingerprint(tail, false); ok {
			return "strform-literal", joinFingerprint(word, fingerprint)
		}
	}
	if dialect == format.EMEE {
		switch command {
		case "PRINTVN":
			if corpusStatementTailNeedsExact(command, tail, dialect, false) && !commandTailPreservationProof(command, tail, dialect, false) {
				return "print", joinFingerprint(word, invalidPrintVCommandTailFingerprint(tail))
			}
			return "print", joinFingerprint(word, printVFingerprintDialect(tail, false, dialect))
		case "PRINTSN":
			if corpusStatementTailNeedsExact(command, tail, dialect, false) {
				return "expression", joinFingerprint(word, invalidCommandTailFingerprint(tail))
			}
			return "expression", joinFingerprint(word, expressionFingerprintDialect(tail, dialect))
		case "PRINTFORMSN":
			if fingerprint, ok := printFormsLiteralFingerprintDialect(tail, dialect); ok {
				return "printforms-literal", joinFingerprint(word, fingerprint)
			}
			return "expression", joinFingerprint(word, expressionFingerprintDialect(tail, dialect))
		case "PRINTFORMN":
			return "form", joinFingerprint(word, formFingerprintDialect(tail, dialect))
		}
	}
	if isPrintFormsCommand(command) {
		if fingerprint, ok := printFormsLiteralFingerprintDialect(tail, dialect); ok {
			return "printforms-literal", joinFingerprint(word, fingerprint)
		}
	}
	if isRawCommand(command, dialect) {
		return "raw", joinFingerprint(word, tail)
	}
	if kind, min, max, ok := corpusStructuredCommand(command, dialect); ok {
		return kind, joinFingerprint(word, structuredCommandFingerprintDialect(command, tail, kind, min, max, dialect))
	}
	if command == "VARSIZE" {
		return "variable", joinFingerprint(word, variableSizeFingerprint(tail))
	}
	if command == "DT_COLUMN_OPTIONS" && dialect == format.EMEE {
		return "keyword-value", joinFingerprint(word, dataTableColumnOptionsFingerprint(tail))
	}
	if isInputCommand(command, dialect) {
		return "input", joinFingerprint(word, inputFingerprint(command, tail, dialect))
	}
	if isInputExpressionCommand(command, dialect) {
		return "input", joinFingerprint(word, inputExpressionFingerprint(command, tail, dialect))
	}
	if command == "TIMES" {
		if corpusStatementTailNeedsExact(command, tail, dialect, false) {
			return "times", joinFingerprint(word, invalidCommandTailFingerprint(tail))
		}
		return "times", joinFingerprint(word, timesFingerprint(tail))
	}
	if isExtraVariableCommand(command) {
		return "variable", joinFingerprint(word, variableCommandFingerprint(tail))
	}
	if command == "SPLIT" || command == "SWAP" {
		return "extra", joinFingerprint(word, extraCommandFingerprint(command, tail))
	}
	if isGraphicsCommand(command) {
		return "graphics", joinFingerprint(word, graphicsFingerprint(command, tail, dialect))
	}
	if isFormCommandExtended(command) {
		return "form", joinFingerprint(word, formFingerprintDialect(tail, dialect))
	}
	if isPrintVCommand(command) {
		if corpusStatementTailNeedsExact(command, tail, dialect, false) && !commandTailPreservationProof(command, tail, dialect, false) {
			return "print", joinFingerprint(word, invalidPrintVCommandTailFingerprint(tail))
		}
		return "print", joinFingerprint(word, printVFingerprintDialect(tail, false, dialect))
	}
	if isMixedExpressionCommand(command) || isArrayCommand(command) || isKeywordCommand(command) {
		fingerprint := expressionFingerprintDialect(tail, dialect)
		if corpusStatementTailNeedsExact(command, tail, dialect, false) {
			fingerprint = invalidCommandTailFingerprint(tail)
		}
		if _, _, _, ok := corpusCommandArity(command, dialect); ok && !corpusCommandShapeValid(command, tail, dialect, false) {
			fingerprint = invalidCommandTailFingerprint(tail)
		}
		return "expression", joinFingerprint(word, fingerprint)
	}
	if isExpressionCommand(command) {
		if corpusStatementTailNeedsExact(command, tail, dialect, false) {
			return "expression", joinFingerprint(word, invalidCommandTailFingerprint(tail))
		}
		return "expression", joinFingerprint(word, expressionFingerprintDialect(tail, dialect))
	}
	if isExpressionLikeCommand(command) {
		if corpusStatementTailNeedsExact(command, tail, dialect, false) {
			return "expression", joinFingerprint(word, invalidCommandTailFingerprint(tail))
		}
		return "expression", joinFingerprint(word, expressionFingerprintDialect(tail, dialect))
	}
	if isDataCommand(command) {
		return "data", joinFingerprint(word, tail)
	}
	if isFormCommand(command) {
		return "form", joinFingerprint(word, formFingerprintDialect(tail, dialect))
	}
	if isPrintCommand(command) {
		return "print", joinFingerprint(word, tail)
	}
	if corpusBuiltinMethod(command, dialect) {
		if corpusStatementTailNeedsExact(command, tail, dialect, false) {
			return "method", joinFingerprint(word, invalidCommandTailFingerprint(tail))
		}
		return "method", joinFingerprint(word, expressionFingerprintDialect(tail, dialect))
	}
	return "command", joinFingerprint(word, tail)
}

func corpusCommandArity(command string, dialect format.Dialect) (min, max int, allowTrailing, ok bool) {
	allowTrailing = true
	unbounded := int(^uint(0) >> 1)
	switch command {
	case "SETFONT", "FONTSTYLE":
		return 0, 1, false, true
	case "LOADDATA", "LOADCHARA", "LOADVAR", "ASSERT", "TOOLTIP_SETDELAY", "TOOLTIP_SETDURATION":
		return 1, 1, false, true
	case "HTML_PRINT":
		max := 2
		if dialect == format.Emuera1824 {
			max = 1
		}
		return 1, max, true, true
	case "PRINTCPERLINE", "SAVENOS":
		return 0, 1, true, true
	case "SETCOLOR", "SETBGCOLOR":
		return 1, 3, true, true
	case "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC":
		return 2, 2, true, true
	case "BAR", "BARL":
		return 3, 3, true, true
	case "TWAIT", "SWAPCHARA", "COPYCHARA":
		return 2, 2, true, true
	case "ADDCHARA", "ADDSPCHARA", "ADDCOPYCHARA", "PICKUPCHARA", "DELCHARA":
		return 1, unbounded, true, true
	case "SAVEDATA":
		return 2, 2, true, true
	case "SAVECHARA":
		return 3, unbounded, true, true
	case "SAVEVAR":
		return 3, 255, true, true
	case "ARRAYREMOVE":
		return 3, 3, true, true
	case "ARRAYSHIFT":
		return 3, 5, true, true
	case "ARRAYCOPY":
		return 2, 2, true, true
	case "ARRAYSORT":
		return 1, 4, true, true
	case "SORTCHARA":
		return 0, 2, true, true
	case "HTML_TAGSPLIT":
		return 1, 3, true, true
	case "TIMES":
		return 2, 2, true, true
	case "PRINTDATA", "PRINTDATAL", "PRINTDATAW", "PRINTDATAK", "PRINTDATAKL", "PRINTDATAKW", "PRINTDATAD", "PRINTDATADL", "PRINTDATADW", "STRDATA":
		return 0, 1, true, true
	case "PRINTSN", "PRINTFORMSN":
		return 1, 1, false, true
	default:
		return 0, 0, false, false
	}
}

func corpusCommandShapeValid(command string, tail []byte, dialect format.Dialect, allowFullwidth bool) bool {
	min, max, allowTrailing, ok := corpusCommandArity(command, dialect)
	if !ok {
		return true
	}
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	if len(trimGrammarSpaceBoth(code, allowFullwidth)) == 0 {
		return min == 0
	}
	commas := topLevelCommas(code)
	fields := splitFingerprintFields(code, commas)
	trailing := len(fields) > 1 && len(trimGrammarSpaceBoth(fields[len(fields)-1], allowFullwidth)) == 0
	if trailing {
		if !allowTrailing {
			return false
		}
		fields = fields[:len(fields)-1]
	}
	if len(fields) < min || len(fields) > max {
		return false
	}
	for _, field := range fields {
		if len(trimGrammarSpaceBoth(field, allowFullwidth)) == 0 {
			return false
		}
	}
	if command == "SETCOLOR" || command == "SETBGCOLOR" {
		if len(fields) != 1 && len(fields) != 3 {
			return false
		}
	}
	return corpusCommandFieldTypesValid(command, fields, dialect, allowFullwidth)
}

type corpusValueType uint8

const (
	corpusValueUnknown corpusValueType = iota
	corpusValueNumeric
	corpusValueString
	corpusValueInvalid
)

func isDataCommand(command string) bool {
	switch command {
	case "PRINTDATA", "PRINTDATAL", "PRINTDATAW", "PRINTDATAK", "PRINTDATAKL", "PRINTDATAKW", "PRINTDATAD", "PRINTDATADL", "PRINTDATADW", "DATA", "ENDDATA", "DATALIST", "ENDLIST", "STRDATA":
		return true
	default:
		return false
	}
}

func isFormCommand(command string) bool {
	switch command {
	case "PRINTFORM", "PRINTFORML", "PRINTFORMW", "PRINTFORMK", "PRINTFORMKL", "PRINTFORMKW", "PRINTFORMD", "PRINTFORMDL", "PRINTFORMDW", "PRINTFORMC", "PRINTFORMLC", "PRINTFORMCK", "PRINTFORMLCK", "PRINTFORMCD", "PRINTFORMLCD", "PRINTSINGLEFORM", "PRINTSINGLEFORMK", "PRINTSINGLEFORMD", "DATAFORM", "RETURNFORM", "CALLFORM", "GOTOFORM", "JUMPFORM", "TRYJUMPFORM", "TRYCALLFORM", "TRYGOTOFORM", "TRYCJUMPFORM", "TRYCCALLFORM", "TRYCGOTOFORM", "CALLFORMF":
		return true
	default:
		return false
	}
}

func isPrintCommand(command string) bool {
	switch command {
	case "PRINT", "PRINTL", "PRINTW", "PRINTV", "PRINTVL", "PRINTVW", "PRINTVK", "PRINTVKL", "PRINTVKW", "PRINTVD", "PRINTVDL", "PRINTVDW", "PRINTK", "PRINTKL", "PRINTKW", "PRINTD", "PRINTDL", "PRINTDW", "DEBUGPRINT", "DEBUGPRINTL", "PRINTSINGLE", "PRINTSINGLEV", "PRINTSINGLEVK", "PRINTSINGLEVD", "PRINTSINGLEK", "PRINTSINGLED", "PRINTPLAIN":
		return true
	default:
		return false
	}
}

func isPrintVCommand(command string) bool {
	switch command {
	case "PRINTV", "PRINTVL", "PRINTVW", "PRINTVK", "PRINTVKL", "PRINTVKW", "PRINTVD", "PRINTVDL", "PRINTVDW", "PRINTSINGLEV", "PRINTSINGLEVK", "PRINTSINGLEVD":
		return true
	default:
		return false
	}
}

func isPrintVCommandDialect(command string, dialect format.Dialect) bool {
	return isPrintVCommand(command) || dialect == format.EMEE && command == "PRINTVN"
}

func isFormCommandDialect(command string, dialect format.Dialect) bool {
	return isFormCommandExtended(command) || dialect == format.EMEE && command == "PRINTFORMN"
}

func isPrintFormsCommandDialect(command string, dialect format.Dialect) bool {
	return isPrintFormsCommand(command) || dialect == format.EMEE && command == "PRINTFORMSN"
}

func isFormCommandExtended(command string) bool {
	switch command {
	case "THROW", "PUTFORM", "DRAWLINEFORM", "PRINTPLAINFORM", "DEBUGPRINTFORM", "DEBUGPRINTFORML", "STRLENFORM", "STRLENFORMU", "ENCODETOUNI", "REUSELASTLINE":
		return true
	default:
		return isFormCommand(command)
	}
}

func isMixedExpressionCommand(command string) bool {
	switch command {
	case "SETCOLOR", "SETBGCOLOR", "SETFONT", "FONTSTYLE", "HTML_PRINT", "LOADDATA", "LOADCHARA", "LOADVAR", "ASSERT", "PRINTCPERLINE", "SAVENOS", "SAVEVAR", "TOOLTIP_SETDELAY", "TOOLTIP_SETDURATION", "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC", "BAR", "BARL", "TWAIT", "SWAPCHARA", "COPYCHARA", "ADDCHARA", "ADDSPCHARA", "DELCHARA", "ADDCOPYCHARA", "PICKUPCHARA", "SAVEDATA", "SAVECHARA", "ARRAYREMOVE", "ARRAYSHIFT", "ARRAYCOPY", "ARRAYSORT", "SORTCHARA", "HTML_TAGSPLIT":
		return true
	case "PRINTSN", "PRINTFORMSN":
		return true
	default:
		return false
	}
}

func isArrayCommand(command string) bool {
	switch command {
	case "ARRAYCOPY", "ARRAYREMOVE", "ARRAYSHIFT", "ARRAYSORT":
		return true
	default:
		return false
	}
}

func isKeywordCommand(command string) bool {
	return command == "SORTCHARA"
}

func isKnownStatementCommandDialect(command string, dialect format.Dialect) bool {
	if corpusDialectRestrictedCommand(command) && dialect != format.EMEE {
		return false
	}
	_, _, _, structured := corpusStructuredCommand(command, dialect)
	if isExpressionCommand(command) || isExpressionLikeCommand(command) || isNoArgCommandDialect(command, dialect) || isFormCallCommand(command) || isFormCommandExtended(command) || isPrintCommand(command) || isDataCommand(command) || isInputCommand(command, dialect) || isInputExpressionCommand(command, dialect) || isExtraVariableCommand(command) || command == "TIMES" || command == "SPLIT" || command == "SWAP" || isGraphicsCommand(command) || isMixedExpressionCommand(command) || isArrayCommand(command) || isKeywordCommand(command) || command == "VARSIZE" || command == "DT_COLUMN_OPTIONS" && dialect == format.EMEE || structured {
		return true
	}
	switch command {
	case "CUSTOMDRAWLINE", "DEBUGPRINTFORM", "DEBUGPRINTFORML", "DEBUGPRINTL", "DRAWLINEFORM", "PRINTC", "PRINTCD", "PRINTCK", "PRINTCPERLINE", "PRINTFORMN", "PRINTFORMSN", "PRINTLC", "PRINTLCD", "PRINTLCK", "PRINTN", "PRINTPLAINFORM", "PRINTVN", "REUSELASTLINE", "TIMES", "VARI", "VARS":
		return true
	default:
		return corpusBuiltinMethod(command, dialect)
	}
}

func isNoArgCommandDialect(command string, dialect format.Dialect) bool {
	switch command {
	case "RESETCOLOR", "RESETBGCOLOR", "FONTBOLD", "FONTITALIC", "FONTREGULAR", "SAVEGLOBAL", "LOADGLOBAL", "RESETDATA", "RESETGLOBAL", "DEBUGCLEAR", "DUMPRAND", "INITRAND", "RESTART", "SAVEGAME", "LOADGAME", "ADDVOIDCHARA":
		return true
	case "OUTPUTLOG":
		return dialect != format.EMEE
	case "INPUTANY", "STOPBGM", "STOPSOUND", "UPDATECHECK", "HTML_PRINT_ISLAND_CLEAR", "CLEARBGIMAGE":
		return dialect == format.EMEE
	case "DO", "REND", "ELSE", "CASEELSE", "CATCH", "ENDIF", "ENDSELECT", "NEXT", "WEND", "ENDNOSKIP", "ENDCATCH", "ENDDATA", "ENDLIST", "ENDFUNC", "BREAK", "CONTINUE", "NOSKIP", "DATALIST", "TRYCALLLIST", "TRYJUMPLIST", "TRYGOTOLIST", "PRINT_ITEM", "PRINT_SHOPITEM", "DRAWLINE", "UPCHECK", "ADDDEFCHARA", "QUIT", "CLEARTEXTBOX", "STOPCALLTRAIN", "DELALLCHARA", "GETTIME", "QUIT_AND_RESTART", "FORCE_QUIT", "FORCE_QUIT_AND_RESTART", "WAIT", "FORCEWAIT", "WAITANYKEY":
		return true
	default:
		return false
	}
}

func noArgFingerprint(tail []byte) []byte {
	if len(tail) == 0 || len(bytes.Trim(tail, " \t")) == 0 {
		return []byte{'V'}
	}
	if tail[0] == ';' {
		return append([]byte{'S'}, tail...)
	}
	trimmed := bytes.TrimLeft(tail, " \t")
	if trimmed[0] == ';' {
		out := []byte{'V', 'C', 0}
		return append(out, commentFingerprint(trimmed)...)
	}
	return append([]byte{'V', 'R', 0}, tail...)
}

func isExtraVariableCommand(command string) bool {
	switch command {
	case "PRINTDATA", "PRINTDATAL", "PRINTDATAW", "PRINTDATAK", "PRINTDATAKL", "PRINTDATAKW", "PRINTDATAD", "PRINTDATADL", "PRINTDATADW", "STRDATA":
		return true
	default:
		return false
	}
}

func corpusDialectRestrictedCommand(command string) bool {
	switch command {
	case "CALLSHARP", "FORCE_QUIT", "FORCE_QUIT_AND_RESTART", "QUIT_AND_RESTART", "SKIPLOG", "TRYCALLF", "TRYCALLFORMF":
		return true
	default:
		return false
	}
}

func corpusPrintDialectRestrictedCommand(command string) bool {
	switch command {
	case "PRINTN", "PRINTVN", "PRINTSN", "PRINTFORMN", "PRINTFORMSN":
		return true
	default:
		return false
	}
}

func corpusUnavailableCommandForFingerprint(command string, dialect format.Dialect) bool {
	return dialect != format.EMEE && (corpusDialectRestrictedCommand(command) || corpusPrintDialectRestrictedCommand(command))
}

func isRawCommand(command string, dialect format.Dialect) bool {
	if command == "CUSTOMDRAWLINE" || command == "PRINTN" {
		return true
	}
	if command == "BEGIN" || command == "CALLEVENT" || command == "ALIGNMENT" || command == "SETCOLORBYNAME" || command == "SETBGCOLORBYNAME" || command == "STRLEN" || command == "STRLENU" {
		return true
	}
	if command == "FORCE_BEGIN" {
		return dialect == format.EMEE
	}
	if dialect == format.EMEE {
		return false
	}
	switch command {
	case "PRINTVN", "PRINTSN", "PRINTFORMN", "PRINTFORMSN":
		return true
	default:
		return false
	}
}
