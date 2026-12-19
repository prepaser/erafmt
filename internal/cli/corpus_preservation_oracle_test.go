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

// Compare expression tokens and retain literal fields byte for byte.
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
	shadows := corpusVarShadows(lines, options)
	records := make([]preservedRecord, 0, len(lines))
	declarations := corpusDeclarations{shadows: shadows[-1]}
	for i := 0; i < len(lines); i++ {
		body := lines[i].body
		head := trimGrammarSpace(body, options.allowFullwidthSpace)
		marked, directive := corpusStripMarkers(head, options)
		if declarations.skipping && corpusDirectiveName(directive, options.allowFullwidthSpace) != "SKIPEND" {
			records = append(records, preservedRecord{i + 1, "skipped", body})
			continue
		}
		if len(head) == 0 {
			continue
		}
		if bytes.Equal(bytes.TrimRightFunc(head, unicode.IsSpace), []byte("{")) {
			end := corpusContinuationEnd(lines, i)
			rows := lines[i+1 : end]
			records = append(records, preservedRecord{i + 1, "continuation-open", trimGrammarSpaceBoth(body, options.allowFullwidthSpace)})
			if options.continuationSeparator == nil {
				for j, row := range rows {
					records = append(records, preservedRecord{i + j + 2, "continuation-interior", row.body})
				}
				logical := trimGrammarSpace(continuationLogicalSource(rows, " "), options.allowFullwidthSpace)
				if len(logical) != 0 && logical[0] == '#' {
					clear(declarations.numeric)
					declarations.prologue = false
				} else {
					marked, head := corpusStripMarkers(logical, options)
					declarations.observe(head, marked, options.allowFullwidthSpace, shadows[i])
				}
			} else if len(rows) > 0 {
				logical := continuationLogicalSource(rows, *options.continuationSeparator)
				marked, head := corpusStripMarkers(logical, options)
				declarations.observe(head, marked, options.allowFullwidthSpace, shadows[i])
				value := continuationFingerprint(rows, *options.continuationSeparator, dialect, options.allowFullwidthSpace, &declarations)
				records = append(records, preservedRecord{i + 2, "continuation", value})
			}
			if end < len(lines) {
				records = append(records, preservedRecord{end + 1, "continuation-close", trimGrammarSpaceBoth(lines[end].body, options.allowFullwidthSpace)})
			}
			i = end
			continue
		}
		declarations.observe(directive, marked, options.allowFullwidthSpace, shadows[i])
		if marked {
			records = append(records, preservedRecord{i + 1, "marked", head})
			continue
		}
		if bytes.Contains(head, []byte("[[")) {
			records = append(records, preservedRecord{i + 1, "alias", head})
			continue
		}
		if head[0] == ';' {
			fingerprint := standaloneCommentFingerprint(head)
			if corpusProtectedComment(head) {
				fingerprint = head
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
		if head[0] == '@' || head[0] == '$' || head[0] == '#' {
			kind := "function-header"
			if head[0] == '$' {
				kind = "goto-label"
			}
			if head[0] == '#' {
				if isDefineDirective(head) {
					records = append(records, preservedRecord{i + 1, "define", defineFingerprintWithFullwidth(head, options.allowFullwidthSpace)})
					continue
				}
				kind = "declaration"
				if !corpusKnownSharpDeclaration(head) && corpusUnknownSharpNeedsExact(head) {
					records = append(records, preservedRecord{i + 1, kind, trimGrammarSpaceRight(head, options.allowFullwidthSpace)})
					continue
				}
			}
			if options.allowFullwidthSpace {
				head = normalizeFullwidthExpressionSpaces(head)
			}
			records = append(records, preservedRecord{i + 1, kind, tokenFingerprint(head)})
			continue
		}
		route := statementRouteForHead(head, dialect, options.allowFullwidthSpace, &declarations)
		kind, fingerprint := route.kind, route.fingerprint
		if route.unknownFallback {
			kind, fingerprint = "unknown", append([]byte(nil), body...)
		}
		records = append(records, preservedRecord{i + 1, kind, fingerprint})
	}
	return records
}

type corpusDeclarations struct {
	numeric  map[string]uint8
	shadows  *corpusShadows
	prologue bool
	depth    int
	skipping bool
}

func corpusContinuationEnd(lines []checkedLine, start int) int {
	i := start + 1
	for i < len(lines) && !bytes.Equal(bytes.TrimSpace(lines[i].body), []byte("}")) {
		i++
	}
	return i
}

func corpusStripMarkers(head []byte, options sourcePreservationOptions) (marked bool, rest []byte) {
	for {
		head = trimGrammarSpace(head, options.allowFullwidthSpace)
		if len(head) < 3 {
			return marked, head
		}
		marker := string(head[:3])
		if marker != ";!;" && marker != ";#;" && (marker != ";^;" || options.dialect != format.EMEE) {
			return marked, head
		}
		marked = true
		head = head[3:]
	}
}

func corpusDirectiveName(head []byte, fullwidth bool) string {
	if len(head) == 0 || head[0] != '[' {
		return ""
	}
	if end := bytes.IndexByte(head, ']'); end > 0 {
		word, _, _ := corpusPreprocessorFields(head[1:end], fullwidth)
		return string(word)
	}
	return ""
}

func (d *corpusDeclarations) observe(head []byte, marked, fullwidth bool, shadows *corpusShadows) {
	if len(head) == 0 || head[0] == ';' {
		return
	}
	switch head[0] {
	case '[':
		switch corpusDirectiveName(head, fullwidth) {
		case "SKIPSTART":
			d.skipping = true
		case "SKIPEND":
			d.skipping = false
		case "IF", "IF_DEBUG", "IF_NDEBUG":
			d.depth++
		case "ENDIF":
			d.depth = max(0, d.depth-1)
		}
	case '@':
		d.shadows = shadows
		clear(d.numeric)
		d.prologue = d.depth == 0
	case '#':
		if d.depth != 0 || marked || bytes.Contains(head, []byte("[[")) {
			clear(d.numeric)
			d.prologue = false
		}
		if !d.prologue {
			return
		}
		if fullwidth {
			head = normalizeFullwidthExpressionSpaces(head)
		}
		left, init, initialized := bytes.Cut(head[:incrementCommentStart(head)], []byte("="))
		fields := bytes.Split(left, []byte(","))
		words := bytes.Fields(fields[0])
		if len(words) < 2 || string(words[0]) != "#DIM" && string(words[0]) != "#DIMS" {
			return
		}
		name := string(words[len(words)-1])
		if d.numeric == nil {
			d.numeric = make(map[string]uint8)
		}
		_, seen := d.numeric[name]
		d.numeric[name] = 0
		if seen || string(words[0]) != "#DIM" || len(fields) > 4 || len(words) > 3 {
			return
		}
		if len(words) == 3 && !strings.EqualFold(string(words[1]), "DYNAMIC") && !strings.EqualFold(string(words[1]), "STATIC") {
			return
		}
		total := int64(1)
		for _, dim := range fields[1:] {
			size, ok := corpusFormConstant(dim)
			if !ok || size <= 0 || size > 1_000_000/total {
				return
			}
			total *= size
		}
		if initialized {
			init = bytes.TrimSuffix(trimCorpusSpace(init), []byte(","))
			if len(fields) > 2 || len(fields) == 2 && bytes.Count(init, []byte(",")) >= int(total) {
				return
			}
			for value := range bytes.SplitSeq(init, []byte(",")) {
				if _, ok := corpusFormConstant(value); !ok {
					return
				}
			}
		}
		d.numeric[name] = uint8(max(1, len(fields)-1))
	default:
		d.prologue = false
	}
}

type corpusShadows struct {
	names   map[string]bool
	unknown bool
}

func corpusVarShadows(lines []checkedLine, options sourcePreservationOptions) map[int]*corpusShadows {
	result := make(map[int]*corpusShadows)
	function, skip := -1, false
	separator := " "
	if options.continuationSeparator != nil {
		separator = *options.continuationSeparator
	}
	for i := 0; i < len(lines); i++ {
		start := i
		body := lines[i].body
		head := trimGrammarSpace(body, options.allowFullwidthSpace)
		if !skip && bytes.Equal(bytes.TrimRightFunc(head, unicode.IsSpace), []byte("{")) {
			i = corpusContinuationEnd(lines, start)
			body = continuationLogicalSource(lines[start+1:i], separator)
			head = trimGrammarSpace(body, options.allowFullwidthSpace)
		}
		_, head = corpusStripMarkers(head, options)
		switch corpusDirectiveName(head, options.allowFullwidthSpace) {
		case "SKIPSTART":
			skip = true
		case "SKIPEND":
			skip = false
		}
		if skip || len(head) == 0 {
			continue
		}
		if head[0] == '@' {
			function = start
			continue
		}
		word, end := firstWord(head)
		if !strings.EqualFold(string(word), "VARS") && !strings.EqualFold(string(word), "VARI") || continuationArgumentSpace(head[end:], options.allowFullwidthSpace) == 0 {
			continue
		}
		tail := head[end:]
		if end := bytes.IndexAny(tail, ",=;"); end >= 0 {
			tail = tail[:end]
		}
		if result[function] == nil {
			result[function] = &corpusShadows{names: make(map[string]bool)}
		}
		if bytes.Contains(tail, []byte("[[")) || options.continuationSeparator == nil && i > start+1 && len(body)-len(head)+end+len(tail) >= len(lines[start+1].body) {
			result[function].unknown = true
		} else if name := bytes.TrimSpace(tail); len(name) > 0 {
			result[function].names[strings.ToUpper(string(name))] = true
		}
	}
	return result
}

func statementRouteForHead(head []byte, dialect format.Dialect, allowFullwidth bool, declarations *corpusDeclarations) statementRoute {
	word, end := firstWord(head)
	upper := strings.ToUpper(string(word))
	route := statementRoute{
		end:   end,
		upper: upper,
	}
	knownStatement := end > 0 && isKnownStatementCommandDialect(upper, dialect) && (end == len(head) || head[end] == ' ' || head[end] == '\t' || head[end] == ';' || allowFullwidth && bytes.HasPrefix(head[end:], []byte("\xE3\x80\x80")))
	knownForm := knownStatement && isFormCommandDialect(upper, dialect)
	if !knownForm && (!knownStatement || corpusDialectRestrictedCommand(upper) || isNoArgCommandDialect(upper, dialect)) {
		if kind, fingerprint := assignmentPreservationFingerprint(head, dialect, allowFullwidth, declarations); kind != "" {
			route.kind, route.fingerprint = kind, fingerprint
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
