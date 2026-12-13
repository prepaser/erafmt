package cli

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/prepaser/erafmt/internal/format"
)

func graphicsFingerprint(command string, tail []byte, dialect format.Dialect) []byte {
	return graphicsFingerprintMode(command, tail, dialect, false)
}

func graphicsFingerprintMode(command string, tail []byte, dialect format.Dialect, allowFullwidth bool) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	if allowFullwidth {
		parts := splitFingerprintFields(code, topLevelCommas(code))
		normalized := make([]byte, 0, len(code))
		for i, part := range parts {
			if i != 0 {
				normalized = append(normalized, ',')
			}
			normalized = append(normalized, normalizeFullwidthExpressionSpaces(part)...)
		}
		code = normalized
	}
	code = normalizeMandatoryMarkerTailTrivia(code, allowFullwidth)
	validationCode := code
	if marker := mandatoryMarkerIndex(code); marker >= 0 {
		suffix := code[marker+3:]
		if commas := topLevelCommas(suffix); len(commas) != 0 && len(trimCorpusSpace(suffix[:commas[0]])) == 0 {
			validationCode = append(append([]byte(nil), code[:marker]...), suffix[commas[0]:]...)
		} else {
			validationCode = code[:marker]
		}
	}
	parts := splitFingerprintFields(validationCode, topLevelCommas(validationCode))
	if len(parts) > 1 && len(trimCorpusSpace(parts[len(parts)-1])) == 0 {
		parts = parts[:len(parts)-1]
	}
	if comment < len(tail) && !corpusProtectedComment(tail[comment:]) && !graphicsCommandGapTrusted(tail, allowFullwidth) {
		return invalidCommandTailFingerprint(tail)
	}
	valid := true
	switch command {
	case "PRINT_IMG":
		if dialect != format.EMEE {
			valid = len(parts) == 1 && graphicsKnownStringFieldMode(parts[0], dialect)
			break
		}
		if len(parts) < 1 || len(parts) > 6 {
			valid = false
			break
		}
		if !graphicsKnownStringFieldMode(parts[0], dialect) {
			valid = false
			break
		}
		names, numeric := 1, false
		for _, part := range parts[1:] {
			switch {
			case graphicsStringFieldMode(part, dialect):
				if numeric || names == 3 {
					valid = false
				}
				names++
			case graphicsNumericFieldMode(part, true, dialect):
				if graphicsNumericUnknownMode(part, dialect) && !numeric && !graphicsDeferredStringExpression(part, dialect) {
					valid = false
				}
				numeric = true
			case graphicsDeferredStringExpression(part, dialect):
				if numeric {
					valid = false
				}
				numeric = true
			default:
				valid = false
			}
		}
		valid = valid && names <= 3
	case "PRINT_RECT":
		valid = (len(parts) == 1 || len(parts) == 4) && graphicsNumericFieldsMode(parts, dialect == format.EMEE, dialect)
	case "PRINT_SPACE":
		valid = len(parts) == 1 && graphicsNumericExpressionFieldMode(parts[0], dialect == format.EMEE, dialect)
	default:
		valid = false
	}
	if !valid {
		if comment < len(tail) && !corpusProtectedComment(tail[comment:]) && graphicsCommandGapTrusted(tail, allowFullwidth) && graphicsDeferredShape(command, parts, dialect) {
			return graphicsInvalidTailFingerprint(tail, comment, allowFullwidth)
		}
		return invalidCommandTailFingerprint(tail)
	}
	var out bytes.Buffer
	out.Write(expressionFingerprint(code))
	if comment < len(tail) {
		out.Write(commentFingerprint(tail[comment:]))
	}
	return out.Bytes()
}

func normalizeMandatoryMarkerTailTrivia(src []byte, allowFullwidth bool) []byte {
	marker := mandatoryMarkerIndex(src)
	if marker < 0 {
		return src
	}
	suffix := src[marker+3:]
	if len(trimGrammarSpaceBoth(suffix, allowFullwidth)) == 0 {
		return src
	}
	trimmed := trimGrammarSpaceRight(suffix, allowFullwidth)
	if len(trimmed) == len(suffix) {
		return src
	}
	out := make([]byte, 0, marker+3+len(trimmed))
	out = append(out, src[:marker+3]...)
	return append(out, trimmed...)
}

func mandatoryMarkerIndex(src []byte) int {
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
		case '{', '%':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end
			}
		case ';':
			if bytes.HasPrefix(src[i:], []byte(";!;")) {
				return i
			}
		}
	}
	return -1
}

func graphicsInvalidTailFingerprint(tail []byte, comment int, allowFullwidth bool) []byte {
	code := bytes.TrimRight(tail[:comment], " \t")
	if allowFullwidth {
		code = trimGrammarSpaceRight(code, true)
	}
	code = commandTail(code)
	out := []byte{'R'}
	out = append(out, code...)
	out = append(out, ' ')
	return append(out, commentFingerprint(tail[comment:])...)
}

func graphicsDeferredShape(command string, parts [][]byte, dialect format.Dialect) bool {
	if len(parts) == 0 || len(trimCorpusSpace(parts[0])) == 0 {
		return false
	}
	switch command {
	case "PRINT_SPACE":
		return len(parts) == 1 && graphicsDeferredNumericField(parts[0], dialect)
	case "PRINT_RECT":
		if len(parts) != 1 && len(parts) != 4 {
			return false
		}
		for _, part := range parts {
			if !graphicsDeferredNumericField(part, dialect) {
				return false
			}
		}
		return true
	case "PRINT_IMG":
		if dialect != format.EMEE || len(parts) < 1 || len(parts) > 6 || !graphicsKnownStringFieldMode(parts[0], dialect) {
			return false
		}
		names, numeric := 1, false
		for _, part := range parts[1:] {
			switch {
			case graphicsStringFieldMode(part, dialect):
				if numeric || names == 3 {
					return false
				}
				names++
			case graphicsNumericFieldMode(part, true, dialect):
				numeric = true
			case graphicsDeferredNumericField(part, dialect):
			default:
				return false
			}
		}
		return true
	default:
		return false
	}
}

func graphicsCommandGapTrusted(tail []byte, allowFullwidth bool) bool {
	if allowFullwidth || len(tail) == 0 || mandatoryMarkerSpan(tail, 0) > 0 {
		return true
	}
	return tail[0] == ' ' || tail[0] == '\t'
}

func graphicsDeferredNumericField(src []byte, dialect format.Dialect) bool {
	if graphicsNumericFieldMode(src, dialect == format.EMEE, dialect) {
		return true
	}
	trimmed := trimCorpusSpace(src)
	if len(trimmed) == 0 || corpusDirectBuiltinValueType(trimmed, dialect) == corpusValueString || corpusDirectBuiltinValueType(trimmed, dialect) == corpusValueInvalid {
		return false
	}
	if corpusQuotedStringExpression(trimmed) {
		return false
	}
	return graphicsNumericUnknownMode(trimmed, dialect)
}

func graphicsNumericFieldsMode(parts [][]byte, allowUnit bool, dialect format.Dialect) bool {
	for _, part := range parts {
		if !graphicsNumericExpressionFieldMode(part, allowUnit, dialect) {
			return false
		}
	}
	return true
}

func graphicsStringFieldMode(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 {
		return false
	}
	if corpusQuotedStringExpression(src) {
		return true
	}
	if src[0] == '"' {
		return printVQuotedEnd(src, 0) == len(src)
	}
	if bytes.HasPrefix(src, []byte(`@"`)) {
		end := quotedFormEnd(src, 0)
		return end == len(src)
	}
	if bytes.HasPrefix(src, []byte(`\@`)) {
		_, _, end, ok := formConditional(src, 0)
		return ok && end+2 == len(src)
	}
	return corpusDirectBuiltinValueType(src, dialect) == corpusValueString
}

func graphicsDeferredStringExpression(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 || corpusExpressionHasAssignmentOperator(src) || corpusStringIndexInvalidForPercent(src, dialect) {
		return false
	}
	if !graphicsNumericExpressionValid(src, true) || graphicsNumericExpressionValid(src, false) && corpusProvenValueType(src, dialect) == corpusValueNumeric {
		return false
	}
	if corpusExpressionHasQuotedFormOperand(src) {
		return true
	}
	if bytes.Contains(src, []byte{'"'}) {
		return graphicsStringRepetitionExpression(src, dialect) || graphicsIndexedStringExpression(src, dialect)
	}
	for i := 0; i < len(src); {
		if !isFingerprintWord(src[i]) {
			i++
			continue
		}
		start := i
		i++
		for i < len(src) && isFingerprintWord(src[i]) {
			i++
		}
		if corpusStringBuiltin(string(src[start:i]), dialect) && bytes.Contains(src, []byte{'*'}) {
			return true
		}
	}
	return false
}

func graphicsStringRepetitionExpression(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	parts := corpusTopLevelBinaryParts(src, '*')
	if len(parts) != 2 {
		return false
	}
	left, right := trimCorpusSpace(parts[0]), trimCorpusSpace(parts[1])
	if corpusQuotedStringExpression(left) || corpusStringBuiltin(string(left), dialect) {
		return corpusProvenValueType(right, dialect) == corpusValueNumeric
	}
	return false
}

func graphicsIndexedStringExpression(src []byte, dialect format.Dialect) bool {
	colon := bytes.IndexByte(src, ':')
	if colon <= 0 || !corpusNameKnown(corpusNumericBuiltinVariableSet, string(trimCorpusSpace(src[:colon]))) {
		return false
	}
	index := corpusStripOuterParens(src[colon+1:])
	return corpusQuotedStringExpression(index) && graphicsNumericExpressionValid(src, true)
}

func corpusTopLevelBinaryParts(src []byte, operator byte) [][]byte {
	parts := make([][]byte, 0, 2)
	start := 0
	depth := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '"', '\'':
			i = printVQuotedEnd(src, i) - 1
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
					i = end - 1
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && src[i] == operator {
				parts = append(parts, src[start:i])
				start = i + 1
			}
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return append(parts, src[start:])
}

func corpusExpressionHasQuotedFormOperand(src []byte) bool {
	for i := 0; i+1 < len(src); i++ {
		if (src[i] == '@' && src[i+1] == '"') || (src[i] == '\\' && src[i+1] == '@') {
			return true
		}
	}
	return false
}

func graphicsKnownStringFieldMode(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 || bytes.Contains(src, []byte(`[[`)) {
		return false
	}
	if value := corpusDirectBuiltinValueType(src, dialect); value == corpusValueNumeric && dialect != format.EMEE || value == corpusValueInvalid {
		return false
	}
	return len(tokenFingerprintCore(src)) != 0
}

func graphicsNumericExpressionValid(src []byte, allowString bool) bool {
	src = trimCorpusSpace(src)
	type group struct {
		open      byte
		call      bool
		index     bool
		questions int
	}
	groups := make([]group, 0, 2)
	wantOperand := true
	indexOperand := false
	numericReference := false
	questions := 0
	insideCall := func() bool {
		for _, current := range groups {
			if current.call || current.index {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(src); {
		if end := mandatoryMarkerSpan(src, i); end > i {
			i = end
			continue
		}
		if corpusHalfSpace(src[i]) {
			for i < len(src) && corpusHalfSpace(src[i]) {
				i++
			}
			continue
		}
		if src[i] == '"' || src[i] == '\'' {
			if !insideCall() && !allowString && !indexOperand || !wantOperand {
				return false
			}
			end := printVQuotedEnd(src, i)
			if end <= i || end > len(src) || src[end-1] != src[i] {
				return false
			}
			numericReference = indexOperand
			i, wantOperand, indexOperand = end, false, false
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			if !insideCall() && !allowString && !indexOperand || !wantOperand {
				return false
			}
			end := quotedFormEnd(src, i)
			if end <= i+2 || end > len(src) || src[end-1] != '"' {
				return false
			}
			numericReference = indexOperand
			i, wantOperand, indexOperand = end, false, false
			continue
		}
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			if !insideCall() && !allowString && !indexOperand || !wantOperand {
				return false
			}
			_, _, end, ok := formConditional(src, i)
			if !ok || end+2 > len(src) {
				return false
			}
			numericReference = indexOperand
			i, wantOperand, indexOperand = end+2, false, false
			continue
		}
		if src[i] == '(' || src[i] == '[' {
			groups = append(groups, group{open: src[i], call: src[i] == '(' && !wantOperand, index: indexOperand, questions: questions})
			questions = 0
			numericReference = false
			indexOperand = false
			wantOperand = true
			i++
			continue
		}
		if src[i] == ')' || src[i] == ']' {
			if len(groups) == 0 || groups[len(groups)-1].open != map[byte]byte{')': '(', ']': '['}[src[i]] {
				return false
			}
			if questions != 0 || wantOperand && !groups[len(groups)-1].call {
				return false
			}
			questions = groups[len(groups)-1].questions
			numericReference = groups[len(groups)-1].index
			groups = groups[:len(groups)-1]
			indexOperand = false
			wantOperand = false
			i++
			continue
		}
		if src[i] == ',' {
			if questions != 0 || len(groups) == 0 || !groups[len(groups)-1].call {
				return false
			}
			wantOperand = true
			i++
			continue
		}
		if src[i] == '@' {
			if wantOperand || !graphicsLocalQualifier(src, i) {
				return false
			}
			wantOperand = true
			i++
			continue
		}
		if strings.ContainsRune("+-*/%=&|!<>^~", rune(src[i])) {
			if src[i] == '=' && (i+1 >= len(src) || src[i+1] != '=') {
				return false
			}
			if i+1 < len(src) && src[i+1] == '=' && src[i] != '!' && src[i] != '<' && src[i] != '>' && src[i] != '=' {
				return false
			}
			if wantOperand && i+1 < len(src) && (src[i] == '+' || src[i] == '-') && src[i+1] == src[i] {
				if i+2 >= len(src) || !isLHSIdentifierStart(src[i+2]) {
					return false
				}
				i += 2
				continue
			}
			if src[i] == '!' && i+1 < len(src) && src[i+1] == '=' {
				if wantOperand {
					return false
				}
				wantOperand = true
				i += 2
				continue
			}
			if !wantOperand && i+1 < len(src) && (src[i] == '!' && (src[i+1] == '&' || src[i+1] == '|') || src[i] == '^' && src[i+1] == '^') {
				wantOperand = true
				i += 2
				continue
			}
			if (src[i] == '+' || src[i] == '-') && i+1 < len(src) && src[i+1] == src[i] {
				if wantOperand {
					return false
				}
				wantOperand = false
				i += 2
				continue
			}
			if wantOperand {
				if !strings.ContainsRune("+-!~", rune(src[i])) {
					return false
				}
			} else if src[i] == '!' || src[i] == '~' {
				return false
			} else {
				wantOperand = true
			}
			i++
			if i < len(src) && (strings.ContainsRune("=|&+-", rune(src[i])) || src[i] == src[i-1] && (src[i] == '<' || src[i] == '>')) {
				i++
			}
			continue
		}
		if src[i] == ':' || src[i] == '?' || src[i] == '#' {
			if wantOperand {
				return false
			}
			indexOperand = src[i] == ':' && numericReference
			if src[i] == '?' {
				questions++
			} else if src[i] == '#' {
				if questions == 0 {
					return false
				}
				questions--
			}
			wantOperand = true
			i++
			continue
		}
		r, size := utf8.DecodeRune(src[i:])
		if size == 1 && r == utf8.RuneError && src[i] >= 0x80 {
			return false
		}
		if r >= utf8.RuneSelf {
			numericReference = indexOperand
			indexOperand = false
			if size == 1 {
				return false
			}
			if wantOperand {
				wantOperand = false
			}
			i += size
			for i < len(src) {
				next, n := utf8.DecodeRune(src[i:])
				if n == 1 && next == utf8.RuneError && src[i] >= 0x80 || next == ' ' || next == '\t' || strings.ContainsRune("()[],+-*/%=&|!<>^~:?#\"'@\\;", next) {
					break
				}
				i += n
			}
			continue
		}
		if r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r == '_' {
			wasIndex := indexOperand
			start := i
			indexOperand = false
			if !wantOperand {
				return false
			}
			i += size
			for i < len(src) {
				next, n := utf8.DecodeRune(src[i:])
				if n == 1 && next == utf8.RuneError && src[i] >= 0x80 || next == ' ' || next == '\t' || strings.ContainsRune("()[],+-*/%=&|!<>^~:?#\"'@\\;", next) {
					break
				}
				i += n
			}
			name := string(src[start:i])
			numericReference = wasIndex || corpusNameKnown(corpusNumericBuiltinVariableSet, name) || len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z'
			wantOperand = false
			continue
		}
		return false
	}
	return len(groups) == 0 && questions == 0 && !wantOperand
}

func graphicsLocalQualifier(src []byte, at int) bool {
	start := at
	for start > 0 {
		b := src[start-1]
		if b != '_' && (b < 'A' || b > 'Z') && (b < 'a' || b > 'z') {
			break
		}
		start--
	}
	name := src[start:at]
	if !bytes.EqualFold(name, []byte("ARG")) && !bytes.EqualFold(name, []byte("ARGS")) && !bytes.EqualFold(name, []byte("LOCAL")) && !bytes.EqualFold(name, []byte("LOCALS")) {
		return false
	}
	return at+1 < len(src) && !corpusHalfSpace(src[at+1]) && !strings.ContainsRune(".+-*/%=!<>|&^~?#)}],:({[$\\'\"@;", rune(src[at+1]))
}

func graphicsNumericField(src []byte, allowUnit bool) bool {
	return graphicsNumericFieldMode(src, allowUnit, format.CommonDialect)
}

func graphicsNumericFieldMode(src []byte, allowUnit bool, dialect format.Dialect) bool {
	if bytes.IndexByte(src, 0) >= 0 && !corpusNulBoundaryExpressionSafe(src, dialect) {
		return false
	}
	return graphicsNumericExpressionFieldMode(src, allowUnit, dialect)
}

func graphicsNumericExpressionFieldMode(src []byte, allowUnit bool, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 || bytes.Contains(src, []byte(`[[`)) {
		return false
	}
	if nul := corpusExpressionNulBoundary(src); nul >= 0 {
		prefix := trimCorpusSpace(src[:nul])
		return graphicsNumericExpressionFieldMode(prefix, allowUnit, dialect) && len(tokenFingerprintCore(src)) != 0
	}
	if len(src) >= 2 && strings.EqualFold(string(src[len(src)-2:]), "px") {
		unitStart := len(src) - 2
		glued := unitStart == 0 || !corpusHalfSpace(src[unitStart-1])
		if glued {
			if !allowUnit {
				return false
			}
			if !graphicsGluedUnitBoundary(src[:unitStart]) {
				return false
			}
			src = bytes.TrimRight(src[:unitStart], " \t")
		} else {
			if !allowUnit {
				return false
			}
			src = bytes.TrimRight(src[:unitStart], " \t")
		}
	}
	if value := corpusDirectBuiltinValueType(src, dialect); value == corpusValueString && dialect != format.EMEE || value == corpusValueInvalid {
		return false
	}
	return len(src) != 0 && graphicsNumericExpressionValid(src, dialect == format.EMEE) && len(tokenFingerprintCore(src)) != 0
}

func graphicsNumericUnknown(src []byte) bool {
	return graphicsNumericUnknownMode(src, format.CommonDialect)
}

func graphicsNumericUnknownMode(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if bytes.IndexByte(src, 0) >= 0 {
		return true
	}
	if len(src) >= 2 && strings.EqualFold(string(src[len(src)-2:]), "px") {
		unitStart := len(src) - 2
		if unitStart == 0 || corpusHalfSpace(src[unitStart-1]) {
			src = bytes.TrimRight(src[:unitStart], " \t")
		} else if graphicsGluedUnitBoundary(src[:unitStart]) {
			src = src[:unitStart]
		}
	}
	if value := corpusDirectBuiltinValueType(src, dialect); value == corpusValueNumeric {
		return false
	}
	for i := 0; i < len(src); i++ {
		b := src[i]
		if b >= 0x80 {
			return true
		}
		if (b < 'A' || b > 'Z') && (b < 'a' || b > 'z') {
			continue
		}
		if (b == 'x' || b == 'X') && i > 0 && src[i-1] == '0' {
			j := i + 1
			for j < len(src) && ((src[j] >= '0' && src[j] <= '9') || (src[j] >= 'a' && src[j] <= 'f') || (src[j] >= 'A' && src[j] <= 'F')) {
				j++
			}
			i = j - 1
			continue
		}
		if (b == 'e' || b == 'E' || b == 'p' || b == 'P') && i > 0 && src[i-1] >= '0' && src[i-1] <= '9' && i+1 < len(src) && src[i+1] >= '0' && src[i+1] <= '9' {
			continue
		}
		if isGraphicsNumericIdentifier(src, i) {
			for i+1 < len(src) && isGraphicsIdentifierByte(src[i+1]) {
				i++
			}
			continue
		}
		return true
	}
	return false
}

func isGraphicsNumericIdentifier(src []byte, start int) bool {
	end := start + 1
	for end < len(src) && isGraphicsIdentifierByte(src[end]) {
		end++
	}
	next := end
	for next < len(src) && corpusHalfSpace(src[next]) {
		next++
	}
	if next < len(src) && (src[next] == '(' || src[next] == '@') {
		return false
	}
	name := string(src[start:end])
	if len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z' {
		return true
	}
	_, known := corpusNumericBuiltinVariableSet[name]
	return known
}

func isGraphicsIdentifierByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= 0x80
}

func graphicsGluedUnitBoundary(src []byte) bool {
	src = bytes.TrimRight(src, " \t")
	if len(src) == 0 {
		return false
	}
	if src[len(src)-1] == ')' || src[len(src)-1] == ']' {
		return true
	}
	for i := 1; i+1 < len(src); i++ {
		if src[i] != 'e' && src[i] != 'E' && src[i] != 'p' && src[i] != 'P' {
			continue
		}
		if src[i-1] < '0' || src[i-1] > '9' || src[i+1] < '0' || src[i+1] > '9' {
			continue
		}
		j := i + 1
		for j < len(src) && src[j] >= '0' && src[j] <= '9' {
			j++
		}
		if j == len(src) {
			return true
		}
	}
	return false
}

func isGraphicsCommand(command string) bool {
	switch command {
	case "PRINT_IMG", "PRINT_RECT", "PRINT_SPACE":
		return true
	default:
		return false
	}
}
