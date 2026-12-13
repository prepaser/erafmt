package cli

import (
	"bytes"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/prepaser/erafmt/internal/format"
)

func printVFingerprintDialect(tail []byte, allowFullwidth bool, dialect format.Dialect) []byte {
	tail = commandTail(tail)
	if len(bytes.Trim(tail, " \t")) == 0 {
		return []byte{'V'}
	}
	if fingerprint, ok := printVAttachedSeparatorFingerprint(tail, allowFullwidth, dialect); ok {
		return fingerprint
	}
	if !printVHasExpression(tail) {
		if fingerprint, ok := printVPlainTailFingerprintDialect(tail, allowFullwidth, dialect); ok {
			return fingerprint
		}
		if comment := incrementCommentStart(tail); comment >= 0 && comment < len(tail) {
			code := bytes.TrimRight(tail[:comment], " \t")
			out := append([]byte(nil), code...)
			out = append(out, ' ')
			return append(out, commentFingerprint(tail[comment:])...)
		}
		if printVTrailingGrammar(tail, allowFullwidth) {
			return trimPrintVTrailingGrammar(tail, allowFullwidth)
		}
		return tail
	}
	var out bytes.Buffer
	for i := 0; i < len(tail); {
		if tail[i] == '\'' {
			end := printVAtomEnd(tail, i)
			fingerprintToken(&out, tail[i:end])
			i = end
			continue
		}
		start := i
		for i < len(tail) {
			switch tail[i] {
			case '\'':
				goto segmentDone
			case '"':
				i = printVQuotedEnd(tail, i)
			default:
				i++
			}
		}
	segmentDone:
		out.Write(tokenFingerprintDialect(tail[start:i], dialect))
	}
	return out.Bytes()
}

func printVAttachedSeparatorFingerprint(tail []byte, allowFullwidth bool, dialect format.Dialect) ([]byte, bool) {
	if len(tail) < 1 || tail[0] != ';' {
		return nil, false
	}
	body := make([]byte, 1, len(tail))
	body[0] = ' '
	body = append(body, tail[1:]...)
	if printVNumericLiteralNeedsExact(body) || corpusExpressionLexicallyIncomplete(body) || printVBoundaryPrefixNeedsExact(body, dialect) || corpusStatementTailNeedsExact("PRINTV", body, dialect, allowFullwidth) {
		return nil, false
	}
	fingerprint := printVFingerprintDialect(body, allowFullwidth, dialect)
	out := []byte{'C', 0, ';'}
	return append(out, fingerprint...), true
}

func printVTrailingGrammar(tail []byte, allowFullwidth bool) bool {
	if comment := incrementCommentStart(tail); comment >= 0 && comment < len(tail) {
		return !corpusProtectedComment(tail[comment:])
	}
	body := trimPrintVTrailingGrammar(tail, allowFullwidth)
	body = trimLeadingGrammarSpace(body)
	if len(body) == 0 {
		return true
	}
	if printVHasKnownAdjacentOperands(body, allowFullwidth) {
		return false
	}
	for i := 0; i < len(body); {
		if body[i] == ' ' || body[i] == '\t' {
			i++
			continue
		}
		if allowFullwidth && bytes.HasPrefix(body[i:], []byte("\u3000")) {
			i += 3
			continue
		}
		r, size := utf8.DecodeRune(body[i:])
		if size == 1 && r == utf8.RuneError && body[i] >= 0x80 {
			return false
		}
		if r == 0 || r >= utf8.RuneSelf || isFingerprintWord(body[i]) || r == '.' {
			i += size
			continue
		}
		return false
	}
	return true
}

func printVHasKnownAdjacentOperands(body []byte, allowFullwidth bool) bool {
	known := 0
	for i := 0; i < len(body); {
		for i < len(body) && (body[i] == ' ' || body[i] == '\t' || allowFullwidth && bytes.HasPrefix(body[i:], []byte("\u3000"))) {
			if allowFullwidth && bytes.HasPrefix(body[i:], []byte("\u3000")) {
				i += 3
			} else {
				i++
			}
		}
		start := i
		for i < len(body) && body[i] != ' ' && body[i] != '\t' && !(allowFullwidth && bytes.HasPrefix(body[i:], []byte("\u3000"))) {
			i++
		}
		if start == i {
			continue
		}
		token := body[start:i]
		if bytes.IndexByte(token, 0) >= 0 {
			continue
		}
		for _, dialect := range []format.Dialect{format.CommonDialect, format.EMEE} {
			value := corpusDirectBuiltinValueType(token, dialect)
			if value == corpusValueNumeric || value == corpusValueString {
				known++
				break
			}
		}
		if known >= 2 {
			return true
		}
	}
	return false
}

func trimPrintVTrailingGrammar(tail []byte, allowFullwidth bool) []byte {
	if allowFullwidth {
		return trimGrammarSpaceRight(tail, true)
	}
	return bytes.TrimRight(tail, " \t")
}

func normalizeFullwidthPrintVPlainTail(tail []byte) []byte {
	for offset := 0; offset < len(tail); {
		rel := bytes.IndexByte(tail[offset:], 0)
		if rel < 0 {
			break
		}
		nul := offset + rel
		if !corpusNulEmbeddedInIdentifier(tail, nul) {
			prefix := normalizeFullwidthPrintVPlainTail(tail[:nul])
			return append(prefix, tail[nul:]...)
		}
		offset = nul + 1
	}
	if comment := incrementCommentStart(tail); comment >= 0 && comment < len(tail) {
		code := normalizeFullwidthPrintVPlainTail(tail[:comment])
		return append(code, tail[comment:]...)
	}
	if printVHasExpression(tail) || !bytes.Contains(tail, []byte("\u3000")) || !printVTrailingGrammar(tail, true) {
		return tail
	}
	out := make([]byte, 0, len(tail))
	for i := 0; i < len(tail); {
		if bytes.HasPrefix(tail[i:], []byte("\u3000")) {
			out = append(out, ' ')
			i += 3
			continue
		}
		out = append(out, tail[i])
		i++
	}
	return out
}

func normalizeFullwidthPrintVTail(tail []byte) []byte {
	if !printVHasExpression(tail) {
		return tail
	}
	var out bytes.Buffer
	start := 0
	for i := 0; i < len(tail); {
		if tail[i] == '\'' {
			out.Write(normalizeFullwidthExpressionSpaces(tail[start:i]))
			end := printVAtomEnd(tail, i)
			out.Write(tail[i:end])
			i = end
			start = i
			continue
		}
		if tail[i] == '"' {
			i = printVQuotedEnd(tail, i)
			continue
		}
		i++
	}
	out.Write(normalizeFullwidthExpressionSpaces(tail[start:]))
	return out.Bytes()
}

func printVQuotedEnd(src []byte, start int) int {
	end, _ := printVQuotedEndComplete(src, start)
	return end
}

func printVQuotedEndComplete(src []byte, start int) (int, bool) {
	for i := start + 1; i < len(src); i++ {
		if src[i] == '\\' {
			if i+1 < len(src) {
				i++
				continue
			}
			return len(src), false
		}
		if src[i] == '"' {
			return i + 1, true
		}
	}
	return len(src), false
}

func printVAtomEnd(src []byte, start int) int {
	for i := start + 1; i < len(src); i++ {
		if src[i] == '\\' {
			i++
			continue
		}
		if src[i] == 0 {
			return len(src)
		}
		if src[i] == ',' {
			return i
		}
	}
	return len(src)
}

func printVHasExpression(src []byte) bool {
	return bytes.ContainsAny(src, "\"',()[]{}+-*/%=!<>|&^~?#:")
}

func printVPlainTailFingerprintDialect(src []byte, allowFullwidth bool, dialect format.Dialect) ([]byte, bool) {
	if mandatoryMarkerIndex(src) >= 0 {
		return nil, false
	}
	if allowFullwidth {
		src = normalizeFullwidthPrintVPlainTail(src)
	}
	comment := incrementCommentStart(src)
	codeEnd := len(src)
	if comment >= 0 && comment < len(src) {
		codeEnd = comment
	}
	if bytes.Contains(src[:codeEnd], []byte("\u3000")) {
		return nil, false
	}
	code := src[:codeEnd]
	leadingDotIdentifier := printVLeadingDotNumericIdentifier(code)
	embeddedNULIdentifier := printVNulEmbeddedIdentifierBody(code)
	if (bytes.IndexByte(code, 0) < 0 && !corpusIdentifierTokenHasControl(code) || leadingDotIdentifier || embeddedNULIdentifier) && !printVNumericLiteralNeedsExact(code) && !corpusExpressionNeedsExact(code, dialect, false, true, false) {
		return tokenFingerprintDialect(src, dialect), true
	}
	var out bytes.Buffer
	lastTokenStart, lastTokenEnd, lastTokenKind, pendingGapStart := -1, -1, 0, -1
	for i := 0; i < codeEnd; {
		if src[i] == 0 {
			out.Write(src[i:])
			return out.Bytes(), true
		}
		if src[i] == ' ' || src[i] == '\t' {
			pendingGapStart = i
			i++
			for i < codeEnd && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		}
		if src[i] >= '0' && src[i] <= '9' {
			end, ok := printVRuntimeNumberEnd(src[:codeEnd], i)
			if !ok {
				return nil, false
			}
			fingerprintToken(&out, src[i:end])
			lastTokenStart, lastTokenEnd, lastTokenKind, pendingGapStart = i, end, 1, -1
			i = end
			continue
		}
		if (src[i] > 0 && src[i] < 0x20 || src[i] == 0x7f) && isLHSIdentifierStart(src[i]) {
			if i+1 < codeEnd && src[i+1] == '.' && !printVLeadingDotNumericIdentifier(src[i:codeEnd]) {
				suffixStart := i
				fingerprintToken(&out, trimPrintVTrailingGrammar(src[suffixStart:codeEnd], allowFullwidth))
				i = codeEnd
				continue
			}
		}
		if !isLHSIdentifierStart(src[i]) {
			suffixStart := i
			if pendingGapStart >= 0 && pendingGapStart == lastTokenEnd {
				if lastTokenKind != 2 || !printVIdentifierTokenDeferred(src[lastTokenStart:lastTokenEnd], dialect) {
					suffixStart = pendingGapStart
				}
			}
			fingerprintToken(&out, trimPrintVTrailingGrammar(src[suffixStart:codeEnd], allowFullwidth))
			i = codeEnd
			continue
		}
		start := i
		for i < codeEnd && isLHSIdentifierByte(src[i]) {
			i++
		}
		fingerprintToken(&out, src[start:i])
		lastTokenStart, lastTokenEnd, lastTokenKind, pendingGapStart = start, i, 2, -1
	}
	if comment >= 0 && comment < len(src) {
		out.WriteByte('C')
		out.WriteByte(0)
		out.Write(commentFingerprint(src[comment:]))
	}
	return out.Bytes(), true
}

func printVNulEmbeddedIdentifierBody(src []byte) bool {
	found := false
	for i, b := range src {
		if b != 0 {
			continue
		}
		if !corpusNulEmbeddedInIdentifier(src, i) {
			return false
		}
		found = true
	}
	return found
}

func printVLeadingDotNumericIdentifier(src []byte) bool {
	start := 0
	prefixControl := false
	for start < len(src) && corpusHalfSpace(src[start]) {
		start++
	}
	if start >= len(src) {
		return false
	}
	if src[start] != '.' {
		if !((src[start] > 0 && src[start] < 0x20 || src[start] == 0x7f) && isLHSIdentifierStart(src[start])) {
			return false
		}
		prefixControl = true
		for start < len(src) && isLHSIdentifierByte(src[start]) {
			start++
		}
	}
	if start >= len(src) || src[start] != '.' || start+1 >= len(src) || src[start+1] < '0' || src[start+1] > '9' {
		return false
	}
	end, ok := printVRuntimeNumberEnd(src, start+1)
	if !ok {
		return false
	}
	for end < len(src) && corpusHalfSpace(src[end]) {
		end++
	}
	if end >= len(src) || !isLHSIdentifierStart(src[end]) {
		return false
	}
	control := prefixControl
	for end < len(src) && isLHSIdentifierByte(src[end]) {
		control = control || src[end] == 0 || src[end] > 0 && src[end] < 0x20 || src[end] == 0x7f
		end++
	}
	return control
}

func printVIdentifierTokenDeferred(src []byte, dialect format.Dialect) bool {
	for _, b := range src {
		if (b > 0 && b < 0x20 || b == 0x7f) && isLHSIdentifierStart(b) {
			return true
		}
	}
	return !corpusExpressionIdentifierKnown(src, dialect)
}

func printVHasNumericIdentifierBoundary(src []byte) bool {
	return printVNumericIdentifierBoundary(src, -1)
}

func corpusNumericIdentifierBoundarySafe(src []byte) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 || mandatoryMarkerIndex(src) >= 0 || bytes.Contains(src, []byte("[[")) || bytes.IndexByte(src, 0) >= 0 || corpusExpressionHasAssignmentOperator(src) || corpusExpressionEndsWithOperator(src) || corpusExpressionLexicallyIncomplete(src) || corpusExpressionHasNestedNamedCall(src) {
		return false
	}
	return printVHasNumericIdentifierBoundary(src) && !printVNumericLiteralNeedsExact(src)
}

func printVNumericIdentifierBoundary(src []byte, joinStart int) bool {
	code := src
	if comment := incrementCommentStart(code); comment >= 0 && comment < len(code) {
		code = code[:comment]
	}
	for i := 0; i < len(code); {
		switch code[i] {
		case '\'', '"':
			i = printVQuotedEnd(code, i)
			continue
		case '@':
			if i+1 < len(code) && code[i+1] == '"' {
				if end := quotedFormEnd(code, i); end > i+2 && end <= len(code) {
					i = end
					continue
				}
			}
		case '\\':
			if i+1 < len(code) && code[i+1] == '@' {
				if _, _, end, ok := formConditional(code, i); ok {
					i = end + 2
					continue
				}
			}
		}
		if code[i] < '0' || code[i] > '9' || i > 0 && isLHSIdentifierByte(code[i-1]) {
			i++
			continue
		}
		end, ok := printVRuntimeNumberEnd(code, i)
		if !ok {
			if end <= i {
				i++
			} else {
				i = end
			}
			continue
		}
		word := end
		for word < len(code) && (code[word] == ' ' || code[word] == '\t') {
			word++
		}
		if word < len(code) && isLHSIdentifierStart(code[word]) && (joinStart < 0 || end <= joinStart && word >= joinStart) {
			return true
		}
		i = end
	}
	return false
}

func printVExpressionProofSource(src []byte) ([]byte, bool) {
	if bytes.IndexByte(src, '\'') < 0 {
		return src, true
	}
	out := make([]byte, 0, len(src))
	depth := 0
	for i := 0; i < len(src); {
		start := i
		switch src[i] {
		case '\'':
			i++
			for i < len(src) && src[i] != ',' && src[i] != 0 {
				if src[i] == '\\' {
					if i+1 == len(src) || src[i+1] == 0 {
						return nil, false
					}
					i++
				}
				i++
			}
			if depth == 0 {
				out = append(out, "RESULT"...)
			} else {
				out = append(out, "UNKNOWN"...)
			}
			if i < len(src) && src[i] == 0 {
				return out, true
			}
			continue
		case '"':
			i = printVQuotedEnd(src, i)
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				i = quotedFormEnd(src, i)
			} else {
				i++
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 2
				} else {
					i++
				}
			} else {
				i++
			}
		case '(', '[':
			depth++
			i++
		case ')', ']':
			if depth > 0 {
				depth--
			}
			i++
		case ';':
			if !bytes.HasPrefix(src[i:], []byte(";!;")) {
				return append(out, src[i:]...), true
			}
			i += 3
		default:
			i++
		}
		out = append(out, src[start:i]...)
	}
	return out, true
}

func printVBoundaryPrefixNeedsExact(src []byte, dialect format.Dialect) bool {
	for i := 0; i < len(src); {
		switch src[i] {
		case '\'':
			i = printVAtomEnd(src, i)
			continue
		case '"':
			i = printVQuotedEnd(src, i)
			continue
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
					i = end
					continue
				}
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 2
					continue
				}
			}
		case ';':
			return false
		case 0:
			if !corpusNulEmbeddedInIdentifier(src, i) {
				prefix := trimCorpusSpace(src[:i])
				return len(prefix) != 0 && printVExpressionPrefixNeedsExact(prefix, dialect)
			}
		}
		i++
	}
	return false
}

func printVExpressionPrefixNeedsExact(src []byte, dialect format.Dialect) bool {
	deferredField := false
	fields := splitFingerprintFields(src, topLevelCommas(src))
	if len(fields) > 1 && len(trimCorpusSpace(fields[len(fields)-1])) == 0 {
		fields = fields[:len(fields)-1]
	}
	for _, field := range fields {
		field = trimCorpusSpace(field)
		if len(field) == 0 {
			return true
		}
		if deferredField {
			continue
		}
		if corpusExpressionHasDeferredOperand(field, dialect) {
			deferredField = true
			continue
		}
		if corpusExpressionNeedsExact(field, dialect, false, true, false) {
			return true
		}
	}
	return false
}

func printVNumericLiteralNeedsExact(src []byte) bool {
	for i := 0; i < len(src); {
		if src[i] == 0 {
			if !corpusNulEmbeddedInIdentifier(src, i) {
				return false
			}
			i++
			continue
		}
		switch src[i] {
		case '\'':
			i = printVAtomEnd(src, i)
			continue
		case '"':
			i = printVQuotedEnd(src, i)
			continue
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
					i = end
					continue
				}
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 2
					continue
				}
			}
		}
		if src[i] < '0' || src[i] > '9' || i > 0 && isLHSIdentifierByte(src[i-1]) {
			i++
			continue
		}
		end, ok := printVRuntimeNumberEnd(src, i)
		if !ok {
			return true
		}
		i = end
	}
	return false
}

func printVRuntimeNumberEnd(src []byte, start int) (int, bool) {
	i, base := start, 10
	if i+1 < len(src) && src[i] == '0' {
		switch src[i+1] {
		case 'x', 'X':
			base, i = 16, i+2
		case 'b', 'B':
			base, i = 2, i+2
		}
	}
	if base != 10 && i < len(src) && src[i] == '+' {
		i++
	}
	digitStart := i
	for i < len(src) && fingerprintDigit(src[i], base) {
		i++
	}
	if i == digitStart {
		return i, false
	}
	if base == 2 && i < len(src) && src[i] >= '2' && src[i] <= '9' {
		for i < len(src) && src[i] >= '0' && src[i] <= '9' {
			i++
		}
		return i, false
	}
	if r, _ := utf8.DecodeRune(src[i:]); r > 127 && r <= 0xffff && unicode.IsDigit(r) {
		return i, false
	}
	mantissaEnd := i
	exponent := i < len(src) && ((base == 10 || base == 2) && (src[i] == 'e' || src[i] == 'E' || src[i] == 'p' || src[i] == 'P') ||
		base == 16 && (src[i] == 'p' || src[i] == 'P'))
	exponentBase := 0
	var exponentDigits []byte
	if !exponent {
		if !printVNumberLiteralFits(src[digitStart:mantissaEnd], nil, base, 0) {
			return i, false
		}
		return i, true
	}
	if src[i] == 'e' || src[i] == 'E' {
		exponentBase = 10
	} else {
		exponentBase = 2
	}
	i++
	invalid := false
	exponentStart := i
	if i < len(src) && src[i] == '-' && base != 10 {
		invalid = true
	}
	if i < len(src) && (src[i] == '+' || src[i] == '-') {
		i++
	}
	exponentDigitsStart := i
	for i < len(src) && fingerprintDigit(src[i], base) {
		i++
	}
	if base == 2 && i < len(src) && src[i] >= '2' && src[i] <= '9' {
		invalid = true
		for i < len(src) && src[i] >= '0' && src[i] <= '9' {
			i++
		}
	}
	if i == exponentDigitsStart {
		return i, false
	}
	if r, _ := utf8.DecodeRune(src[i:]); r > 127 && r <= 0xffff && unicode.IsDigit(r) {
		return i, false
	}
	exponentDigits = src[exponentStart:i]
	if invalid || !printVNumberLiteralFits(src[digitStart:mantissaEnd], exponentDigits, base, exponentBase) {
		return i, false
	}
	return i, true
}

func printVNumberLiteralFits(mantissa, exponent []byte, base, exponentBase int) bool {
	value, ok := printVBitInteger(mantissa, base)
	if !ok {
		return false
	}
	if exponentBase == 0 {
		return true
	}
	power, ok := printVBitInteger(exponent, base)
	if !ok {
		return false
	}
	if int32(power) == 0 {
		return true
	}
	number := float64(value) * math.Pow(float64(exponentBase), float64(int32(power)))
	return !math.IsNaN(number) && !math.IsInf(number, 0) && number >= float64(math.MinInt64) && number <= float64(math.MaxInt64)
}

func printVBitInteger(src []byte, base int) (int64, bool) {
	if base == 10 {
		value, err := strconv.ParseInt(string(src), base, 64)
		return value, err == nil
	}
	if len(src) > 0 && src[0] == '+' {
		src = src[1:]
	}
	value, err := strconv.ParseUint(string(src), base, 64)
	return int64(value), err == nil
}
