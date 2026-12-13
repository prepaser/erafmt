package cli

import (
	"bytes"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/prepaser/erafmt/internal/format"
)

type checkedLine struct {
	body, ending []byte
}

type preservedRecord struct {
	line int
	kind string
	data []byte
}

type sourcePreservationOptions struct {
	dialect               format.Dialect
	continuationSeparator *string
	allowFullwidthSpace   bool
}

type statementRoute struct {
	end             int
	upper           string
	kind            string
	fingerprint     []byte
	unknownFallback bool
}

func checkedLines(src []byte) []checkedLine {
	var lines []checkedLine
	for len(src) != 0 {
		i := bytes.IndexAny(src, "\r\n")
		if i < 0 {
			lines = append(lines, checkedLine{body: src})
			break
		}
		end := i + 1
		if src[i] == '\r' && end < len(src) && src[end] == '\n' {
			end++
		}
		lines = append(lines, checkedLine{src[:i], src[i:end]})
		src = src[end:]
	}
	return lines
}

// checkSourcePreserved compares nonblank semantic records rather than physical
// layout. It permits the formatter's ASCII trivia edits in proven expression,
// declaration, preprocessor, assignment-boundary, and comment regions. Raw
// print/data/form literals, quoted strings, macro bodies, assignment RHS values,
// and continuation interiors remain byte-sensitive. This is a conservative
// lexical contract, not a replacement for the runtime parser.
func checkSourcePreserved(original, output []byte) error {
	return checkSourcePreservedOptions(original, output, sourcePreservationOptions{dialect: format.CommonDialect})
}

func checkSourcePreservedDialect(original, output []byte, dialect format.Dialect) error {
	return checkSourcePreservedOptions(original, output, sourcePreservationOptions{dialect: dialect})
}

func checkSourcePreservedOptions(original, output []byte, options sourcePreservationOptions) error {
	a, b := preservedRecordsOptions(original, options), preservedRecordsOptions(output, options)
	for i, j := 0, 0; i < len(a) && j < len(b); i, j = i+1, j+1 {
		if a[i].kind != b[j].kind || !bytes.Equal(a[i].data, b[j].data) {
			return fmt.Errorf("source payload changed near lines %d and %d (%s/%s)", a[i].line, b[j].line, a[i].kind, b[j].kind)
		}
	}
	if len(a) != len(b) {
		return fmt.Errorf("semantic record count changed (%d to %d)", len(a), len(b))
	}
	return nil
}

func preservedRecordsOptions(src []byte, options sourcePreservationOptions) []preservedRecord {
	dialect := options.dialect
	lines := checkedLines(src)
	records := make([]preservedRecord, 0, len(lines))
	continuation := false
	continuationStart := 0
	continuationRows := make([]checkedLine, 0)
	for i, line := range lines {
		body := line.body
		head := trimGrammarSpace(body, options.allowFullwidthSpace)
		if continuation {
			if bytes.Equal(bytes.TrimSpace(body), []byte("}")) {
				if options.continuationSeparator != nil && len(continuationRows) != 0 {
					records = append(records, preservedRecord{continuationStart + 1, "continuation", continuationFingerprint(continuationRows, *options.continuationSeparator, dialect, options.allowFullwidthSpace)})
				}
				records = append(records, preservedRecord{i + 1, "continuation-close", append([]byte(nil), trimGrammarSpaceBoth(body, options.allowFullwidthSpace)...)})
				continuation = false
				continuationRows = continuationRows[:0]
				continue
			}
			if options.continuationSeparator != nil {
				continuationRows = append(continuationRows, line)
			} else {
				records = append(records, preservedRecord{i + 1, "continuation-interior", append([]byte(nil), body...)})
			}
			continue
		}
		if len(trimGrammarSpaceBoth(body, options.allowFullwidthSpace)) == 0 {
			continue
		}
		if bytes.Equal(bytes.TrimRightFunc(head, unicode.IsSpace), []byte("{")) {
			records = append(records, preservedRecord{i + 1, "continuation-open", append([]byte(nil), trimGrammarSpaceBoth(body, options.allowFullwidthSpace)...)})
			continuation = true
			continuationStart = i + 1
			continuationRows = continuationRows[:0]
			continue
		}
		rawHead := head
		markers, head := stripMarkers(head)
		if len(markers) != 0 {
			records = append(records, preservedRecord{i + 1, "marked", append([]byte(nil), rawHead...)})
			continue
		}
		if bytes.Contains(head, []byte("[[")) {
			records = append(records, preservedRecord{i + 1, "alias", append([]byte(nil), head...)})
			continue
		}
		if head[0] == ';' {
			fingerprint := standaloneCommentFingerprint(head)
			if corpusProtectedComment(head) {
				fingerprint = append([]byte(nil), head...)
			}
			records = append(records, preservedRecord{i + 1, "comment", fingerprint})
			continue
		}
		if head[0] == '[' {
			fingerprint, trusted := corpusPreprocessorFingerprintMode(head, options.allowFullwidthSpace)
			if !trusted {
				fingerprint = append([]byte(nil), body...)
			}
			records = append(records, preservedRecord{i + 1, "preprocessor", fingerprint})
			continue
		}
		if head[0] == '@' {
			value := head
			if options.allowFullwidthSpace {
				value = normalizeFullwidthExpressionSpaces(value)
			}
			records = append(records, preservedRecord{i + 1, "function-header", tokenFingerprint(value)})
			continue
		}
		if head[0] == '$' {
			value := head
			if options.allowFullwidthSpace {
				value = normalizeFullwidthExpressionSpaces(value)
			}
			records = append(records, preservedRecord{i + 1, "goto-label", tokenFingerprint(value)})
			continue
		}
		if head[0] == '#' {
			value := head
			if isDefineDirective(head) {
				records = append(records, preservedRecord{i + 1, "define", defineFingerprintWithFullwidth(value, options.allowFullwidthSpace)})
			} else if !corpusKnownSharpDeclaration(head) {
				if corpusUnknownSharpNeedsExact(head) {
					value = trimGrammarSpaceRight(value, options.allowFullwidthSpace)
					records = append(records, preservedRecord{i + 1, "declaration", value})
				} else {
					if options.allowFullwidthSpace {
						value = normalizeFullwidthExpressionSpaces(value)
					}
					records = append(records, preservedRecord{i + 1, "declaration", tokenFingerprint(value)})
				}
			} else {
				if options.allowFullwidthSpace {
					value = normalizeFullwidthExpressionSpaces(value)
				}
				records = append(records, preservedRecord{i + 1, "declaration", tokenFingerprint(value)})
			}
			continue
		}
		route := statementRouteForHead(head, dialect, options.allowFullwidthSpace)
		kind, fingerprint := route.kind, route.fingerprint
		if route.unknownFallback {
			kind, fingerprint = "unknown", append([]byte(nil), body...)
		}
		records = append(records, preservedRecord{i + 1, kind, fingerprint})
	}
	if continuation && options.continuationSeparator != nil && len(continuationRows) != 0 {
		records = append(records, preservedRecord{continuationStart + 1, "continuation", continuationFingerprint(continuationRows, *options.continuationSeparator, dialect, options.allowFullwidthSpace)})
	}
	return records
}

func statementRouteForHead(head []byte, dialect format.Dialect, allowFullwidth bool) statementRoute {
	word, end := firstWord(head)
	upper := strings.ToUpper(string(word))
	route := statementRoute{
		end:   end,
		upper: upper,
	}
	knownStatement := end > 0 && isKnownStatementCommandDialect(upper, dialect) && (end == len(head) || head[end] == ' ' || head[end] == '\t' || head[end] == ';' || allowFullwidth && bytes.HasPrefix(head[end:], []byte("\xE3\x80\x80")))
	knownForm := knownStatement && isFormCommandDialect(upper, dialect)
	if !knownForm && (!knownStatement || corpusDialectRestrictedCommand(upper) || isNoArgCommandDialect(upper, dialect)) {
		if fingerprint, ok := assignmentPreservationFingerprint(head, allowFullwidth); ok {
			route.kind, route.fingerprint = "assignment", fingerprint
			return route
		}
	}
	if !knownStatement {
		if fingerprint, ok := incrementFingerprintWithFullwidth(head, allowFullwidth); ok {
			route.kind, route.fingerprint = "increment", fingerprint
			return route
		}
	}
	if end == 0 {
		route.kind, route.unknownFallback = "unknown", true
		return route
	}
	route.kind, route.fingerprint = statementFingerprintDialectWithFullwidth(upper, word, head[end:], dialect, allowFullwidth)
	if route.kind == "" {
		route.kind, route.unknownFallback = "unknown", true
		return route
	}
	if route.kind == "command" && !knownStatement {
		route.unknownFallback = true
	}
	return route
}

func trimGrammarSpace(src []byte, allowFullwidth bool) []byte {
	for {
		src = bytes.TrimLeft(src, " \t")
		if !allowFullwidth || !bytes.HasPrefix(src, []byte("\xE3\x80\x80")) {
			return src
		}
		src = src[3:]
	}
}

func trimGrammarSpaceBoth(src []byte, allowFullwidth bool) []byte {
	src = bytes.Trim(src, " \t")
	if !allowFullwidth {
		return src
	}
	for {
		changed := false
		if bytes.HasPrefix(src, []byte("\xE3\x80\x80")) {
			src = src[3:]
			changed = true
		}
		if bytes.HasSuffix(src, []byte("\xE3\x80\x80")) {
			src = src[:len(src)-3]
			changed = true
		}
		if !changed {
			return src
		}
		src = bytes.Trim(src, " \t")
	}
}

func trimCorpusSpace(src []byte) []byte {
	return bytes.Trim(src, " \t")
}

func corpusPreprocessorFingerprintMode(src []byte, allowFullwidth bool) ([]byte, bool) {
	raw := func() ([]byte, bool) {
		return append([]byte(nil), src...), false
	}
	if len(src) < 2 || src[0] != '[' {
		return raw()
	}
	close := bytes.IndexByte(src, ']')
	if close < 0 {
		return raw()
	}
	first, second, count := corpusPreprocessorFields(src[1:close], allowFullwidth)
	if count == 0 {
		return raw()
	}
	var name string
	expected := 1
	switch {
	case bytes.Equal(first, []byte("IF")):
		name, expected = "IF", 2
	case bytes.Equal(first, []byte("ELSEIF")):
		name, expected = "ELSEIF", 2
	case bytes.Equal(first, []byte("IF_DEBUG")):
		name = "IF_DEBUG"
	case bytes.Equal(first, []byte("IF_NDEBUG")):
		name = "IF_NDEBUG"
	case bytes.Equal(first, []byte("ELSE")):
		name = "ELSE"
	case bytes.Equal(first, []byte("ENDIF")):
		name = "ENDIF"
	case bytes.Equal(first, []byte("SKIPSTART")):
		name = "SKIPSTART"
	case bytes.Equal(first, []byte("SKIPEND")):
		name = "SKIPEND"
	default:
		return raw()
	}
	if name == "IF" || name == "ELSEIF" {
		expected = 2
		if count == expected && !corpusPreprocessorCondition(second) {
			return raw()
		}
	}
	if count != expected {
		return raw()
	}
	tail := trimGrammarSpace(src[close+1:], allowFullwidth)
	if len(tail) != 0 && (tail[0] != ';' || corpusExecutableMarker(tail) || bytes.Contains(tail, []byte("[["))) {
		return raw()
	}
	value := src
	if allowFullwidth {
		tailStart := len(src) - len(tail)
		prefix := normalizeFullwidthExpressionSpaces(src[:tailStart])
		value = make([]byte, 0, len(prefix)+len(tail))
		value = append(value, prefix...)
		value = append(value, tail...)
	}
	return tokenFingerprint(value), true
}

func corpusPreprocessorFields(src []byte, allowFullwidth bool) (first, second []byte, count int) {
	spaceSize := func(pos int) int {
		if src[pos] == ' ' || src[pos] == '\t' {
			return 1
		}
		if allowFullwidth && bytes.HasPrefix(src[pos:], []byte("\xE3\x80\x80")) {
			return 3
		}
		return 0
	}
	pos := 0
	for pos < len(src) {
		size := spaceSize(pos)
		if size == 0 {
			break
		}
		pos += size
	}
	if pos == len(src) {
		return nil, nil, 0
	}
	start := pos
	for pos < len(src) && spaceSize(pos) == 0 {
		pos++
	}
	first, count = src[start:pos], 1
	for pos < len(src) {
		size := spaceSize(pos)
		if size == 0 {
			break
		}
		pos += size
	}
	if pos == len(src) {
		return first, nil, count
	}
	start = pos
	for pos < len(src) && spaceSize(pos) == 0 {
		pos++
	}
	second, count = src[start:pos], 2
	for pos < len(src) {
		size := spaceSize(pos)
		if size == 0 {
			return first, second, 3
		}
		pos += size
	}
	return first, second, count
}

func corpusExecutableMarker(src []byte) bool {
	return len(src) >= 3 && src[0] == ';' && (src[1] == '!' || src[1] == '#') && src[2] == ';'
}

func mandatoryMarkerSpan(src []byte, start int) int {
	rest := trimLeadingGrammarSpace(src[start:])
	if !bytes.HasPrefix(rest, []byte(";!;")) {
		return start
	}
	return len(src) - len(trimLeadingGrammarSpace(rest[3:]))
}

func corpusPreprocessorCondition(src []byte) bool {
	if len(src) == 0 {
		return false
	}
	for len(src) != 0 {
		r, size := utf8.DecodeRune(src)
		if r == '\u3000' || r == ' ' || r == '\t' || strings.ContainsRune(".+-*/%=!<>|&^~?#)}],:({[$\\'\"@;", r) {
			return false
		}
		src = src[size:]
	}
	return true
}

func statementFingerprintDialectWithFullwidth(command string, word, tail []byte, dialect format.Dialect, allowFullwidth bool) (string, []byte) {
	if nul := corpusStatementNulBoundary(command, tail, dialect, allowFullwidth); nul >= 0 {
		kind, prefix := statementPrefixFingerprintDialectWithFullwidth(command, word, tail[:nul], dialect, allowFullwidth)
		return kind, appendPreservedField(appendPreservedField([]byte{'N'}, prefix), tail[nul:])
	}
	return statementPrefixFingerprintDialectWithFullwidth(command, word, tail, dialect, allowFullwidth)
}

func statementPrefixFingerprintDialectWithFullwidth(command string, word, tail []byte, dialect format.Dialect, allowFullwidth bool) (string, []byte) {
	if corpusUnavailableCommandForFingerprint(command, dialect) {
		return "unknown", append(append([]byte(nil), word...), tail...)
	}
	if allowFullwidth {
		tail = normalizeFullwidthCommandGap(tail)
		if isFormCallCommand(command) {
			return "form-call", joinFingerprint(word, formCallFingerprintFullwidthDialect(tail, dialect))
		}
		if isPlainCallCommand(command) {
			return "expression", joinFingerprint(word, callFingerprintModeDialect(tail, true, dialect, false))
		}
		deferredSaveVar := command == "SAVEVAR" && corpusSAVEVARTailMalformedDeferredFallback(tail, dialect, true)
		if corpusStatementUsesExpressionProof(command, dialect) && corpusStatementTailNeedsExact(command, tail, dialect, true) && !commandTailPreservationProof(command, tail, dialect, true) && !deferredSaveVar {
			if isPrintVCommandDialect(command, dialect) && bytes.IndexByte(tail, 0) >= 0 && !printVNumericLiteralNeedsExact(tail) && !printVBoundaryPrefixNeedsExact(tail, dialect) {
				return "print", joinFingerprint(word, printVFingerprintDialect(tail, true, dialect))
			}
			if mandatoryMarkerIndex(tail) >= 0 {
				return "unknown", joinFingerprint(word, expressionFingerprintDialect(normalizeFullwidthExpressionSpacesDialect(tail, dialect), dialect))
			}
			if isPrintVCommandDialect(command, dialect) {
				tail = normalizeUnknownPrintVCommandGap(tail)
			} else {
				tail = normalizeUnknownKnownCommandGap(tail)
			}
			return "unknown", append(append([]byte(nil), word...), tail...)
		}
		kind, _, _, structured := corpusStructuredCommand(command, dialect)
		_, _, _, bounded := corpusCommandArity(command, dialect)
		tail = normalizeTrustedCommandGapWithArity(tail, bounded, structured && kind != "form-any", isGraphicsCommand(command))
		if command == "SAVEVAR" {
			return "expression", joinFingerprint(word, saveVarFingerprint(tail, dialect, true))
		}
		if isInputCommand(command, dialect) {
			normalized := normalizeFullwidthInputTail(command, tail, dialect)
			if fullwidthTailNeedsExact(command, tail, dialect) {
				return "unknown", append(append([]byte(nil), word...), tail...)
			}
			tail = normalized
		} else if isInputExpressionCommand(command, dialect) {
			normalized := normalizeFullwidthInputExpressionTail(command, tail, dialect)
			if fullwidthTailNeedsExact(command, tail, dialect) {
				return "unknown", append(append([]byte(nil), word...), tail...)
			}
			tail = normalized
		} else if kind, min, max, ok := corpusStructuredCommand(command, dialect); ok {
			if kind == "form-any" {
				tail = normalizeFullwidthStructuredFormTail(tail, min)
			} else {
				normalized := normalizeFullwidthStructuredExpressionTail(command, tail, min, max)
				if fullwidthTailNeedsExact(command, tail, dialect) {
					return "unknown", append(append([]byte(nil), word...), tail...)
				}
				tail = normalized
			}
			return kind, joinFingerprint(word, structuredCommandFingerprintDialect(command, tail, kind, min, max, dialect))
		} else if isGraphicsCommand(command) {
			return "graphics", joinFingerprint(word, graphicsFingerprintMode(command, tail, dialect, true))
		} else if command == "SPLIT" || command == "SWAP" {
			tail = normalizeFullwidthExpressionSpaces(tail)
		} else if isPrintVCommandDialect(command, dialect) {
			tail = normalizeFullwidthPrintVTail(tail)
			tail = normalizeFullwidthPrintVPlainTail(tail)
		} else if command == "STRFORM" {
			if fingerprint, ok := directSTRFORMLiteralFingerprintDialect(tail, allowFullwidth, dialect); ok {
				return "strform-literal", joinFingerprint(word, fingerprint)
			}
			if !printFormsTailOpaque(tail) {
				tail = normalizeFullwidthExpressionSpaces(tail)
			}
		} else if isPrintFormsCommandDialect(command, dialect) {
			if !printFormsTailOpaque(tail) {
				tail = normalizeFullwidthPrintFormsTail(tail)
			}
		} else if isFormCommandDialect(command, dialect) {
			tail = normalizeFullwidthFormPayloadDialect(tail, dialect)
		} else if isExpressionCommand(command) || isExpressionLikeCommand(command) || isNoArgCommandDialect(command, dialect) || isMixedExpressionCommand(command) || isArrayCommand(command) || isKeywordCommand(command) || corpusBuiltinMethod(command, dialect) || isExtraVariableCommand(command) || command == "TIMES" || command == "VARSIZE" || command == "DT_COLUMN_OPTIONS" {
			normalized := normalizeFullwidthCommandExpression(command, tail, dialect)
			if fullwidthTailNeedsExact(command, tail, dialect) {
				return "unknown", append(append([]byte(nil), word...), tail...)
			}
			tail = normalized
		}
	}
	return statementFingerprintDialect(command, word, tail, dialect)
}

func normalizeTrustedCommandGapWithArity(tail []byte, bounded, structured, graphics bool) []byte {
	if !bounded && !structured && !graphics {
		return tail
	}
	body := trimLeadingGrammarSpace(tail)
	if len(body) == 0 || len(body) == len(tail) || body[0] == ';' || body[0] == ',' {
		return tail
	}
	return append([]byte{' '}, body...)
}

func normalizeUnknownKnownCommandGap(tail []byte) []byte {
	body := trimLeadingGrammarSpace(tail)
	if len(body) == len(tail) || len(body) == 0 || body[0] == ';' || body[0] == ',' {
		return tail
	}
	return append([]byte{' '}, body...)
}

func normalizeUnknownPrintVCommandGap(tail []byte) []byte {
	body := trimGrammarSpace(tail, true)
	if len(body) == len(tail) || len(body) == 0 {
		return tail
	}
	out := make([]byte, 0, len(body)+1)
	out = append(out, ' ')
	return append(out, body...)
}

func commandTailPreservationProof(command string, tail []byte, dialect format.Dialect, allowFullwidth bool) bool {
	printV := isPrintVCommandDialect(command, dialect)
	if printV {
		if !printVHasExpression(tail) {
			_, ok := printVPlainTailFingerprintDialect(tail, allowFullwidth, dialect)
			return ok
		}
		if allowFullwidth {
			tail = normalizeFullwidthExpressionSpacesDialect(tail, dialect)
		}
		return bytes.Equal(expressionFingerprintDialect(tail, dialect), tokenFingerprintDialect(tail, dialect)) && printVHasNumericIdentifierBoundary(tail)
	}
	if command != "SAVEVAR" {
		return false
	}
	if allowFullwidth {
		tail = normalizeFullwidthExpressionSpacesDialect(tail, dialect)
	}
	if !bytes.Equal(expressionFingerprintDialect(tail, dialect), tokenFingerprintDialect(tail, dialect)) {
		return false
	}
	return printVHasNumericIdentifierBoundary(tail)
}

func fullwidthTailNeedsExact(command string, tail []byte, dialect format.Dialect) bool {
	if (command == "SETCOLOR" || command == "SETBGCOLOR") && !corpusStatementTailNeedsExact(command, tail, dialect, true) {
		return false
	}
	comment := corpusCommandCommentStart(tail)
	fields := splitFingerprintFields(tail[:comment], topLevelCommas(tail[:comment]))
	if len(fields) > 1 && len(trimGrammarSpaceBoth(fields[len(fields)-1], true)) == 0 {
		allowTrailing := corpusStructuredAllowsTrailing(command) || corpusInputAllowsTrailing(command, dialect)
		if _, _, allowed, ok := corpusCommandArity(command, dialect); ok {
			allowTrailing = allowTrailing || allowed
		}
		if allowTrailing {
			fields = fields[:len(fields)-1]
		}
	}
	for i, field := range fields {
		if corpusCommandFieldType(command, i, dialect) != corpusValueNumeric {
			continue
		}
		candidate := normalizeFullwidthExpressionSpaces(field)
		if !graphicsNumericExpressionValid(trimCorpusSpace(candidate), dialect == format.EMEE) || len(tokenFingerprintCore(trimCorpusSpace(candidate))) == 0 {
			return true
		}
	}
	return false
}

func normalizeFullwidthCommandExpression(command string, tail []byte, dialect format.Dialect) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	fields := splitFingerprintFields(tail[:comment], topLevelCommas(tail[:comment]))
	code := tail[:comment]
	if len(trimGrammarSpaceBoth(code, true)) == 0 {
		fields = nil
	}
	trailing := len(fields) > 1 && len(trimGrammarSpaceBoth(fields[len(fields)-1], true)) == 0
	if trailing {
		fields = fields[:len(fields)-1]
	}
	valid := true
	if min, max, allowTrailing, ok := corpusCommandArity(command, dialect); ok {
		if trailing && !allowTrailing || len(fields) < min || len(fields) > max {
			return tail
		}
		for _, field := range fields {
			if len(trimGrammarSpaceBoth(field, true)) == 0 {
				return tail
			}
		}
		if command == "TIMES" && (len(fields) != 2 || !validTimesCoefficientFingerprint(trimGrammarSpaceBoth(fields[1], true))) {
			return tail
		}
		if !corpusCommandFieldTypesValid(command, fields, dialect, true) {
			return tail
		}
	}
	switch command {
	case "SETCOLOR", "SETBGCOLOR":
		valid = len(fields) == 1 || len(fields) == 3
	case "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC":
		valid = len(fields) == 2
	case "ARRAYSORT":
		valid = len(fields) >= 1 && len(fields) <= 4
	}
	if !valid {
		return tail
	}
	if _, _, _, bounded := corpusCommandArity(command, dialect); bounded {
		for _, field := range fields {
			if len(trimGrammarSpaceBoth(field, true)) == 0 {
				return tail
			}
		}
	}
	return normalizeFullwidthExpressionSpacesDialect(tail, dialect)
}

func normalizeFullwidthCommandGap(src []byte) []byte {
	if !bytes.HasPrefix(src, []byte("\xE3\x80\x80")) || mandatoryMarkerSpan(src, 0) > 0 {
		return src
	}
	out := make([]byte, 0, len(src))
	out = append(out, ' ')
	return append(out, src[3:]...)
}

func assignmentPreservationFingerprint(src []byte, allowFullwidth bool) ([]byte, bool) {
	index, operator := assignmentOperator(src)
	if index < 0 {
		return nil, false
	}
	left := src[:index]
	if allowFullwidth {
		left = normalizeFullwidthExpressionSpaces(left)
	}
	if !assignmentLHS(left) {
		return nil, false
	}
	if !allowFullwidth {
		return assignmentFingerprint(src, index, operator), true
	}
	right := src[index+operator:]
	if bytes.Equal(src[index:index+operator], []byte("=")) || bytes.Equal(src[index:index+operator], []byte("==")) {
		right = bytes.TrimLeft(right, " \t")
	} else {
		right = normalizeFullwidthExpressionSpaces(right)
	}
	canonical := make([]byte, 0, len(left)+operator+len(right))
	canonical = append(canonical, left...)
	canonical = append(canonical, src[index:index+operator]...)
	canonical = append(canonical, right...)
	return assignmentFingerprint(canonical, len(left), operator), true
}

func incrementFingerprintWithFullwidth(src []byte, allowFullwidth bool) ([]byte, bool) {
	if !allowFullwidth {
		return incrementFingerprint(src)
	}
	comment := incrementCommentStart(src)
	code := normalizeFullwidthExpressionSpaces(src[:comment])
	canonical := append(append([]byte(nil), code...), src[comment:]...)
	return incrementFingerprint(canonical)
}

func trimLeadingGrammarSpace(src []byte) []byte {
	for {
		switch {
		case len(src) != 0 && (src[0] == ' ' || src[0] == '\t'):
			src = src[1:]
		case bytes.HasPrefix(src, []byte("\xE3\x80\x80")):
			src = src[3:]
		default:
			return src
		}
	}
}

func defineFingerprintWithFullwidth(src []byte, allowFullwidth bool) []byte {
	if !allowFullwidth {
		return defineFingerprint(src)
	}
	const keyword = "#DEFINE"
	nameStart := len(keyword)
	for nameStart < len(src) {
		if src[nameStart] == ' ' || src[nameStart] == '\t' {
			nameStart++
			continue
		}
		if bytes.HasPrefix(src[nameStart:], []byte("\xE3\x80\x80")) {
			nameStart += 3
			continue
		}
		break
	}
	nameEnd := nameStart
	for nameEnd < len(src) && isFingerprintWord(src[nameEnd]) {
		if bytes.HasPrefix(src[nameEnd:], []byte("\xE3\x80\x80")) {
			break
		}
		nameEnd++
	}
	if nameStart == len(keyword) || nameEnd == nameStart || nameEnd < len(src) && src[nameEnd] != ' ' && src[nameEnd] != '\t' && !bytes.HasPrefix(src[nameEnd:], []byte("\xE3\x80\x80")) {
		return append([]byte(nil), src...)
	}
	bodyStart := nameEnd
	for bodyStart < len(src) {
		if src[bodyStart] == ' ' || src[bodyStart] == '\t' {
			bodyStart++
			continue
		}
		if bytes.HasPrefix(src[bodyStart:], []byte("\xE3\x80\x80")) {
			bodyStart += 3
			continue
		}
		break
	}
	if bodyStart == len(src) {
		bodyStart = nameEnd
	}
	out := append([]byte(nil), src[:len(keyword)]...)
	out = append(out, 0)
	out = append(out, src[nameStart:nameEnd]...)
	out = append(out, 0)
	return append(out, src[bodyStart:]...)
}
