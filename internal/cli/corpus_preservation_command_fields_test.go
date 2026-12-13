package cli

import (
	"bytes"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusSAVEVARDestinationsValid(fields [][]byte, dialect format.Dialect, allowFullwidth bool) bool {
	seen := make(map[string]struct{})
	for _, field := range fields[2:] {
		if allowFullwidth {
			field = normalizeFullwidthExpressionSpaces(field)
		}
		field = corpusStripMandatoryMarkers(field)
		field = corpusStripOuterParens(field)
		unaryPlus := len(field) != 0 && field[0] == '+'
		if unaryPlus {
			field = corpusStripOuterParens(field[1:])
		}
		if !assignmentLHS(field) {
			return false
		}
		end := 0
		for end < len(field) && isLHSIdentifierByte(field[end]) {
			end++
		}
		name := string(field[:end])
		if unaryPlus && corpusStringBuiltin(name, dialect) {
			return false
		}
		if corpusNameKnown(corpusCharacterBuiltinVariableSet, name) || corpusNameKnown(corpusReadOnlyBuiltinVariableSet, name) || dialect == format.EMEE && corpusNameKnown(corpusModernReadOnlyBuiltinVariableSet, name) {
			return false
		}
		pos := end
		for pos < len(field) && corpusHalfSpace(field[pos]) {
			pos++
		}
		_, numeric := corpusNumericBuiltinVariableSet[name]
		numeric = numeric || len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z'
		known := numeric || corpusStringBuiltin(name, dialect)
		if known && (pos == len(field) || field[pos] != '@') {
			if _, duplicate := seen[name]; duplicate {
				return false
			}
			seen[name] = struct{}{}
		}
	}
	return true
}

func corpusStripMandatoryMarkers(src []byte) []byte {
	marker := []byte(";!;")
	if !bytes.Contains(src, marker) {
		return src
	}
	out := make([]byte, 0, len(src))
	for len(src) != 0 {
		pos := bytes.Index(src, marker)
		if pos < 0 {
			return append(out, src...)
		}
		out = append(out, src[:pos]...)
		src = src[pos+len(marker):]
	}
	return out
}

func saveVarFingerprint(tail []byte, dialect format.Dialect, allowFullwidth bool) []byte {
	comment := corpusCommandCommentStart(tail)
	code := tail[:comment]
	fields := splitFingerprintFields(code, topLevelCommas(code))
	if allowFullwidth {
		for i, field := range fields {
			fields[i] = normalizeFullwidthExpressionSpaces(field)
		}
	}
	trailing := false
	if len(fields) > 1 && len(trimGrammarSpaceBoth(fields[len(fields)-1], allowFullwidth)) == 0 {
		trailing = true
		fields = fields[:len(fields)-1]
	}
	deferred := corpusSAVEVARDeferredShape(fields, dialect)
	if corpusSAVEVARMalformedDeferredFallback(fields, dialect) {
		return tokenFingerprintDialect(tail, dialect)
	}
	if len(fields) > 255 || len(fields) < 3 && !deferred || !deferred && !corpusCommandFieldTypesValid("SAVEVAR", fields, dialect, allowFullwidth) {
		return invalidCommandTailFingerprint(tail)
	}
	var out bytes.Buffer
	for i, field := range fields {
		if len(trimGrammarSpaceBoth(field, allowFullwidth)) == 0 {
			return invalidCommandTailFingerprint(tail)
		}
		if i != 0 {
			out.WriteByte(',')
		}
		out.Write(saveVarFieldFingerprint(field, allowFullwidth))
	}
	if trailing {
		out.WriteByte(',')
	}
	if comment < len(tail) {
		out.WriteByte('C')
		out.WriteByte(0)
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func corpusSAVEVARMalformedDeferredFallback(fields [][]byte, dialect format.Dialect) bool {
	if len(fields) != 1 {
		return false
	}
	field := trimCorpusSpace(fields[0])
	if printVNumericLiteralNeedsExact(field) {
		return false
	}
	if corpusSAVEVARDeferredCallField(field, dialect) {
		return true
	}
	if len(field) < 2 || field[0] != '"' {
		return false
	}
	end := printVQuotedEnd(field, 0)
	for end < len(field) && corpusHalfSpace(field[end]) {
		end++
	}
	if end <= 1 || end >= len(field) || field[end] < '0' || field[end] > '9' {
		return false
	}
	for end < len(field) && field[end] >= '0' && field[end] <= '9' {
		end++
	}
	for end < len(field) && corpusHalfSpace(field[end]) {
		end++
	}
	return end < len(field) && field[end] == '(' && corpusSAVEVARFieldMayExpand(field, dialect)
}

func corpusSAVEVARTailMalformedDeferredFallback(tail []byte, dialect format.Dialect, allowFullwidth bool) bool {
	comment := corpusCommandCommentStart(tail)
	code := tail[:comment]
	fields := splitFingerprintFields(code, topLevelCommas(code))
	if allowFullwidth {
		for i, field := range fields {
			fields[i] = normalizeFullwidthExpressionSpaces(field)
		}
	}
	return corpusSAVEVARMalformedDeferredFallback(fields, dialect)
}

func corpusSAVEVARDeferredCallField(field []byte, dialect format.Dialect) bool {
	if len(field) == 0 || !isLHSIdentifierStart(field[0]) {
		return false
	}
	end := 1
	for end < len(field) && isLHSIdentifierByte(field[end]) {
		end++
	}
	name := string(field[:end])
	for end < len(field) && corpusHalfSpace(field[end]) {
		end++
	}
	if end >= len(field) || field[end] != '(' {
		return false
	}
	if len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z' || corpusNameKnown(corpusNumericBuiltinVariableSet, name) || corpusStringBuiltin(name, dialect) || corpusBuiltinMethod(name, dialect) {
		return false
	}
	return true
}

func corpusSAVEVARDeferredShape(fields [][]byte, dialect format.Dialect) bool {
	if len(fields) == 0 {
		return false
	}
	for _, field := range fields {
		field = trimCorpusSpace(field)
		if len(field) == 0 || bytes.Contains(field, []byte("[[")) || bytes.Contains(field, []byte(";#;")) || bytes.Contains(field, []byte(";^;")) {
			return false
		}
	}
	for _, field := range fields {
		field = trimCorpusSpace(field)
		if corpusSAVEVARFieldMayExpand(field, dialect) {
			return true
		}
		if value := corpusProvenValueType(field, dialect); value == corpusValueNumeric || value == corpusValueInvalid {
			return false
		}
	}
	return false
}

func corpusSAVEVARFieldMayExpand(src []byte, dialect format.Dialect) bool {
	if len(src) == 0 {
		return false
	}
	if bytes.HasPrefix(src, []byte(`@"`)) {
		end, complete := quotedFormEndComplete(src, 0)
		return complete && end == len(src)
	}
	if bytes.HasPrefix(src, []byte(`\@`)) {
		_, _, end, ok := formConditional(src, 0)
		return ok && end+2 == len(src)
	}
	if corpusQuotedStringExpression(src) {
		return false
	}
	if value := corpusDirectBuiltinValueType(src, dialect); value != corpusValueUnknown {
		return false
	}
	for i := 0; i < len(src); {
		if src[i] == '"' {
			i = printVQuotedEnd(src, i)
			continue
		}
		if src[i] == 0 || src[i] >= 0x7f {
			return true
		}
		if src[i] >= '0' && src[i] <= '9' {
			i = fingerprintNumberEnd(src, i)
			continue
		}
		if isFingerprintWord(src[i]) && (src[i] < 0x80) {
			start := i
			i++
			for i < len(src) && isFingerprintWord(src[i]) && src[i] < 0x80 {
				i++
			}
			name := string(src[start:i])
			for i < len(src) && corpusHalfSpace(src[i]) {
				i++
			}
			if i < len(src) && (src[i] == '(' || src[i] == '@') {
				return true
			}
			if !corpusNameKnown(corpusNumericBuiltinVariableSet, name) && !corpusStringBuiltin(name, dialect) && !(len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z') {
				return true
			}
			continue
		}
		i++
	}
	return false
}

func saveVarFieldFingerprint(src []byte, allowFullwidth bool) []byte {
	if allowFullwidth {
		src = normalizeFullwidthExpressionSpaces(src)
	}
	return expressionFingerprint(src)
}

func corpusCommandCommentStart(src []byte) int {
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '"':
			i = printVQuotedEnd(src, i) - 1
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
					i = end - 1
				}
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 1
				}
			}
		case ';':
			if bytes.HasPrefix(src[i:], []byte(";!;")) {
				i += 2
				continue
			}
			return i
		}
	}
	return len(src)
}

func corpusStructuredCommand(command string, dialect format.Dialect) (kind string, min, max int, ok bool) {
	if command == "TOOLTIP_SETCOLOR" {
		return "expression", 2, 2, true
	}
	if dialect != format.EMEE {
		switch command {
		case "AWAIT", "INPUTMOUSEKEY", "RANDOMIZE":
			return "expression", 0, 1, true
		}
		return "", 0, 0, false
	}
	switch command {
	case "AWAIT", "INPUTMOUSEKEY", "RANDOMIZE", "BREAKBUTTON":
		return "expression", 0, 1, true
	case "SETBGMVOLUME", "SETSOUNDVOLUME", "TOOLTIP_SETFONTSIZE", "TOOLTIP_CUSTOM", "TOOLTIP_FORMAT", "TOOLTIP_IMG", "PLAYBGM", "TOOLTIP_SETFONT":
		return "expression", 1, 1, true
	case "PLAYSOUND", "HTML_PRINT_ISLAND":
		return "expression", 1, 2, true
	case "SETBGIMAGE":
		return "form-any", 1, 255, true
	case "REMOVEBGIMAGE":
		return "form-any", 1, 255, true
	default:
		return "", 0, 0, false
	}
}

func structuredCommandFingerprintDialect(command string, tail []byte, kind string, min, max int, dialect format.Dialect) []byte {
	if kind == "form-any" {
		return formAnyFingerprint(tail)
	}
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	if len(trimCorpusSpace(code)) == 0 {
		if min == 0 {
			return noArgFingerprint(tail)
		}
		return invalidCommandTailFingerprint(tail)
	}
	parts := splitFingerprintFields(code, topLevelCommas(code))
	trailing := len(parts) > 1 && len(trimCorpusSpace(parts[len(parts)-1])) == 0
	if trailing {
		if !corpusStructuredAllowsTrailing(command) {
			return invalidCommandTailFingerprint(tail)
		}
		parts = parts[:len(parts)-1]
	}
	if len(parts) < min || len(parts) > max {
		return invalidCommandTailFingerprint(tail)
	}
	for _, part := range parts {
		if len(trimCorpusSpace(part)) == 0 {
			return invalidCommandTailFingerprint(tail)
		}
	}
	if !corpusCommandFieldTypesValid(command, parts, format.EMEE, false) {
		return invalidCommandTailFingerprint(tail)
	}
	var out bytes.Buffer
	out.Write(expressionFingerprintDialect(code, dialect))
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func invalidCommandTailFingerprint(tail []byte) []byte {
	if mandatoryMarkerIndex(tail) >= 0 {
		return append([]byte{'R'}, expressionFingerprint(tail)...)
	}
	body := bytes.TrimLeft(tail, " \t")
	if len(body) != 0 && body[0] != ';' && body[0] != ',' {
		tail = commandTail(tail)
	}
	return append([]byte{'R'}, tail...)
}

func invalidPrintVCommandTailFingerprint(tail []byte) []byte {
	body := bytes.TrimLeft(tail, " \t")
	if len(body) != 0 && body[0] == ',' {
		tail = append([]byte{' '}, body...)
	}
	return invalidCommandTailFingerprint(tail)
}

func corpusStructuredAllowsTrailing(command string) bool {
	switch command {
	case "TOOLTIP_SETCOLOR", "PLAYSOUND", "HTML_PRINT_ISLAND":
		return true
	default:
		return false
	}
}

func formAnyFingerprint(tail []byte) []byte {
	if len(tail) == 0 || (tail[0] != ' ' && tail[0] != '\t' && tail[0] != ';') {
		return append([]byte{'R'}, tail...)
	}
	semicolon := tail[0] == ';'
	tail = tail[1:]
	tail = bytes.TrimLeft(tail, " ")
	var fingerprint []byte
	if len(tail) == 0 {
		fingerprint = []byte{'R'}
	} else {
		fingerprint = formFingerprint(tail)
	}
	if semicolon {
		return append([]byte{';'}, fingerprint...)
	}
	return fingerprint
}

func variableSizeFingerprint(tail []byte) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	name := trimCorpusSpace(tail[:comment])
	if !bareIdentifier(name) {
		return append([]byte{'R'}, tail...)
	}
	out := append([]byte{'V'}, name...)
	if comment < len(tail) {
		out = append(out, commentFingerprint(tail[comment:])...)
	}
	return out
}

func bareIdentifier(src []byte) bool {
	if len(src) == 0 || !isLHSIdentifierStart(src[0]) {
		return false
	}
	for _, b := range src[1:] {
		if !isLHSIdentifierByte(b) {
			return false
		}
	}
	return true
}

func dataTableColumnOptionsFingerprint(tail []byte) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	parts := splitFingerprintFields(code, topLevelCommas(code))
	trailing := len(parts) > 0 && len(trimCorpusSpace(parts[len(parts)-1])) == 0
	if trailing {
		parts = parts[:len(parts)-1]
	}
	if len(parts) < 4 || (len(parts)-2)%2 != 0 {
		return append([]byte{'R'}, tail...)
	}
	var out bytes.Buffer
	for i, part := range parts {
		if i != 0 {
			out.WriteByte(',')
		}
		field := trimCorpusSpace(part)
		if len(field) == 0 {
			return append([]byte{'R'}, tail...)
		}
		if i >= 2 && i%2 == 0 {
			if !bytes.EqualFold(field, []byte("DEFAULT")) {
				return append([]byte{'R'}, tail...)
			}
			out.Write(field)
			continue
		}
		out.Write(expressionFingerprint(field))
	}
	if trailing {
		out.WriteByte(',')
	}
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func timesFingerprint(tail []byte) []byte {
	if mandatoryMarkerIndex(tail) >= 0 {
		return timesMarkerFingerprint(tail)
	}
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	parts := splitFingerprintFields(code, topLevelCommas(code))
	trailing := len(parts) > 2 && len(trimCorpusSpace(parts[len(parts)-1])) == 0
	if trailing {
		parts = parts[:len(parts)-1]
	}
	if len(parts) != 2 {
		return append([]byte{'R'}, tail...)
	}
	coefficient := trimCorpusSpace(parts[1])
	if !validTimesCoefficientFingerprint(coefficient) {
		return append([]byte{'R'}, tail...)
	}
	var out bytes.Buffer
	out.Write(expressionFingerprint(parts[0]))
	out.WriteByte(',')
	out.Write(coefficient)
	if trailing {
		out.WriteByte(',')
	}
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func timesMarkerFingerprint(tail []byte) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	commas := topLevelCommas(code)
	if len(commas) != 1 {
		return append([]byte{'R'}, tail...)
	}
	comma := commas[0]
	second := code[comma+1:]
	trimmed := trimLeadingGrammarSpace(second)
	if !bytes.HasPrefix(trimmed, []byte(";!;")) {
		second = trimmed
	}
	canonical := make([]byte, 0, len(code))
	canonical = append(canonical, code[:comma+1]...)
	canonical = append(canonical, second...)
	out := append([]byte{'R'}, canonical...)
	if comment < len(tail) {
		out = append(out, commentFingerprint(tail[comment:])...)
	}
	return out
}

func timesOverflowCoefficientSafe(tail []byte, allowFullwidth bool) bool {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	fields := splitFingerprintFields(tail[:comment], topLevelCommas(tail[:comment]))
	if len(fields) != 2 {
		return false
	}
	coefficient := trimGrammarSpaceBoth(fields[1], allowFullwidth)
	return mandatoryMarkerIndex(coefficient) < 0 && validTimesCoefficientFingerprint(coefficient) && printVNumericLiteralNeedsExact(coefficient)
}

func validTimesCoefficientFingerprint(src []byte) bool {
	if len(src) == 0 {
		return false
	}
	i := 0
	if src[i] == '+' || src[i] == '-' {
		i++
		if i == len(src) {
			return false
		}
	}
	digits := 0
	for i < len(src) && src[i] >= '0' && src[i] <= '9' {
		i++
		digits++
	}
	if i < len(src) && src[i] == '.' {
		i++
		for i < len(src) && src[i] >= '0' && src[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(src) && (src[i] == 'e' || src[i] == 'E') {
		i++
		if i < len(src) && src[i] == '-' {
			i++
		}
		exponent := i
		for i < len(src) && src[i] >= '0' && src[i] <= '9' {
			i++
		}
		if exponent == i {
			return false
		}
	}
	return i == len(src)
}

func variableCommandFingerprint(tail []byte) []byte {
	if len(trimCorpusSpace(tail)) == 0 {
		return []byte{'V'}
	}
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	commas := topLevelCommas(code)
	trailing := len(commas) == 1 && len(trimCorpusSpace(code[commas[0]+1:])) == 0
	if len(commas) != 0 && !trailing {
		return append([]byte{'R'}, tail...)
	}
	if trailing {
		if len(trimCorpusSpace(code[:commas[0]])) == 0 {
			return append([]byte{'R'}, tail...)
		}
		code = code[:commas[0]]
	}
	left := trimCorpusSpace(code)
	if len(left) == 0 {
		if comment < len(tail) {
			return noArgFingerprint(tail)
		}
		return []byte{'V'}
	}
	if !assignmentLHS(left) {
		return append([]byte{'R'}, tail...)
	}
	var out bytes.Buffer
	out.Write(expressionFingerprint(code))
	if trailing {
		out.WriteByte(',')
	}
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func extraCommandFingerprint(command string, tail []byte) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	parts := splitFingerprintFields(code, topLevelCommas(code))
	trailing := len(parts) > 1 && len(trimCorpusSpace(parts[len(parts)-1])) == 0
	if trailing {
		parts = parts[:len(parts)-1]
	}
	wantMin, wantMax := 3, 4
	if command == "SWAP" {
		wantMin, wantMax = 2, 2
	}
	if len(parts) < wantMin || len(parts) > wantMax {
		return append([]byte{'R'}, tail...)
	}
	for i, part := range parts {
		field := trimCorpusSpace(part)
		if command == "SWAP" || i >= 2 {
			if !assignmentLHS(field) {
				return append([]byte{'R'}, tail...)
			}
		}
	}
	var out bytes.Buffer
	out.Write(expressionFingerprint(code))
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}
