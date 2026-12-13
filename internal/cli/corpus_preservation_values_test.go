package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusKnownMixedExpressionNeedsExact(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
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
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 1
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth != 0 || !strings.ContainsRune("+-*/%&|^<>!=", rune(src[i])) {
				continue
			}
			if i > start && (src[i] == '+' || src[i] == '-') && src[i-1] == src[i] {
				continue
			}
			if i+1 < len(src) && ((src[i] == '<' || src[i] == '>' || src[i] == '!') && (src[i+1] == '=' || src[i+1] == src[i]) || src[i] == '=' && src[i+1] == '=') {
				i++
			}
			parts = append(parts, src[start:i])
			start = i + 1
		}
	}
	if len(parts) == 0 {
		return false
	}
	parts = append(parts, src[start:])
	hasNumeric, hasString := false, false
	for _, part := range parts {
		part = corpusStripOuterParens(part)
		if corpusExpressionHasQuotedFormOperand(part) || bytes.IndexByte(part, 0) >= 0 {
			return false
		}
		switch corpusExpressionValueType(part, dialect) {
		case corpusValueNumeric:
			hasNumeric = true
		case corpusValueString:
			hasString = true
		case corpusValueUnknown:
			return false
		case corpusValueInvalid:
			return true
		}
	}
	return hasNumeric && hasString
}

func corpusComparisonExpressionValid(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	if len(src) == 0 {
		return false
	}
	if parts := corpusTopLevelLogicalParts(src); len(parts) > 1 {
		for _, part := range parts {
			if !corpusComparisonExpressionValid(part, dialect) {
				return false
			}
		}
		return true
	}
	if src[0] == '!' && (len(src) == 1 || src[1] != '=') {
		operand := trimCorpusSpace(src[1:])
		return len(operand) != 0 && corpusExpressionValueType(operand, dialect) == corpusValueNumeric
	}
	if parts := corpusTopLevelLogicalParts(src); len(parts) > 1 {
		for _, part := range parts {
			if !corpusComparisonExpressionValid(part, dialect) {
				return false
			}
		}
		return true
	}
	parts := make([][]byte, 0, 2)
	start, depth := 0, 0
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
			if depth == 0 && i+1 < len(src) && (bytes.Equal(src[i:i+2], []byte("&&")) || bytes.Equal(src[i:i+2], []byte("||"))) {
				parts = append(parts, src[start:i])
				i++
				start = i + 1
			}
		}
	}
	if len(parts) != 0 {
		parts = append(parts, src[start:])
		for _, part := range parts {
			if !corpusComparisonExpressionValid(part, dialect) {
				return false
			}
		}
		return true
	}
	depth = 0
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
			if depth != 0 || !strings.ContainsRune("<>=!", rune(src[i])) {
				continue
			}
			if i > 0 && strings.ContainsRune("<>=!", rune(src[i-1])) {
				continue
			}
			opStart, opLen := i, 1
			if src[i] == '!' && (i+1 >= len(src) || src[i+1] != '=') || (src[i] == '<' || src[i] == '>') && i+1 < len(src) && src[i+1] == src[i] {
				return false
			}
			if i+1 < len(src) && (src[i+1] == '=' || src[i+1] == src[i] && (src[i] == '<' || src[i] == '>')) {
				opLen = 2
			}
			if opLen == 1 && src[i] == '=' {
				return false
			}
			left := trimCorpusSpace(src[:opStart])
			rightStart := opStart + opLen
			right := trimCorpusSpace(src[rightStart:])
			if len(left) == 0 || len(right) == 0 {
				return false
			}
			lt, rt := corpusExpressionValueType(left, dialect), corpusExpressionValueType(right, dialect)
			if lt == corpusValueInvalid || rt == corpusValueInvalid || lt != corpusValueUnknown && rt != corpusValueUnknown && lt != rt {
				return false
			}
			return true
		}
	}
	return corpusExpressionValueType(src, dialect) == corpusValueNumeric && graphicsNumericExpressionValid(src, dialect == format.EMEE)
}

func corpusComparisonExpressionHasKnownOperands(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	if len(src) == 0 {
		return false
	}
	if parts := corpusTopLevelLogicalParts(src); len(parts) > 1 {
		for _, part := range parts {
			if corpusComparisonExpressionHasKnownOperands(part, dialect) {
				return true
			}
		}
		return false
	}
	if src[0] == '!' && (len(src) == 1 || src[1] != '=') {
		operand := trimCorpusSpace(src[1:])
		return len(operand) != 0 && corpusExpressionValueType(operand, dialect) == corpusValueNumeric
	}
	if parts := corpusTopLevelLogicalParts(src); len(parts) > 1 {
		for _, part := range parts {
			if corpusComparisonExpressionHasKnownOperands(part, dialect) {
				return true
			}
		}
		return false
	}
	start, depth := 0, 0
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
			if depth == 0 && i+1 < len(src) && (bytes.Equal(src[i:i+2], []byte("&&")) || bytes.Equal(src[i:i+2], []byte("||"))) {
				if corpusComparisonExpressionHasKnownOperands(src[start:i], dialect) || corpusComparisonExpressionHasKnownOperands(src[i+2:], dialect) {
					return true
				}
				return false
			}
		}
	}
	depth = 0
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
			if depth != 0 || !strings.ContainsRune("<>=!", rune(src[i])) {
				continue
			}
			if i > 0 && strings.ContainsRune("<>=!", rune(src[i-1])) {
				continue
			}
			opStart, opLen := i, 1
			if src[i] == '!' && (i+1 >= len(src) || src[i+1] != '=') || (src[i] == '<' || src[i] == '>') && i+1 < len(src) && src[i+1] == src[i] {
				return false
			}
			if i+1 < len(src) && src[i+1] == '=' {
				opLen = 2
			}
			if opLen == 1 && src[i] == '=' {
				return false
			}
			left := trimCorpusSpace(src[:opStart])
			right := trimCorpusSpace(src[opStart+opLen:])
			if len(left) == 0 || len(right) == 0 {
				return false
			}
			lt, rt := corpusExpressionValueType(left, dialect), corpusExpressionValueType(right, dialect)
			return lt != corpusValueUnknown && rt != corpusValueUnknown
		}
	}
	return corpusExpressionValueType(src, dialect) == corpusValueNumeric && graphicsNumericExpressionValid(src, dialect == format.EMEE)
}

func corpusTopLevelLogicalParts(src []byte) [][]byte {
	parts := make([][]byte, 0, 2)
	start, depth := 0, 0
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
			if depth == 0 && i+1 < len(src) && (src[i : i+2][0] == '&' && src[i : i+2][1] == '&' || src[i : i+2][0] == '|' && src[i : i+2][1] == '|') {
				parts = append(parts, src[start:i])
				i++
				start = i + 1
			}
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return append(parts, src[start:])
}

func corpusPercentMixedExpressionNeedsExact(src []byte, dialect format.Dialect) bool {
	if !corpusKnownMixedExpressionNeedsExact(src, dialect) {
		return false
	}
	if corpusStringConcatenationExpression(src, dialect) {
		return false
	}
	return !corpusPercentStringMultiplicationExpression(src, dialect)
}

func corpusStringConcatenationExpression(src []byte, dialect format.Dialect) bool {
	parts := corpusTopLevelBinaryParts(corpusStripOuterParens(src), '+')
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !corpusStringExpressionValue(part, dialect) {
			return false
		}
	}
	return true
}

func corpusStringExpressionValue(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	if corpusExpressionValueType(src, dialect) == corpusValueString {
		return true
	}
	if corpusStringConcatenationExpression(src, dialect) {
		return true
	}
	parts := corpusTopLevelBinaryParts(src, '*')
	if len(parts) != 2 {
		return false
	}
	left, right := trimCorpusSpace(parts[0]), trimCorpusSpace(parts[1])
	leftNumeric := corpusExpressionValueType(left, dialect) == corpusValueNumeric
	rightNumeric := corpusExpressionValueType(right, dialect) == corpusValueNumeric
	return (corpusStringExpressionValue(left, dialect) && rightNumeric) || (leftNumeric && corpusStringExpressionValue(right, dialect))
}

func corpusPercentStringMultiplicationExpression(src []byte, dialect format.Dialect) bool {
	parts := corpusTopLevelBinaryParts(corpusStripOuterParens(src), '*')
	if len(parts) != 2 {
		return false
	}
	left, right := trimCorpusSpace(parts[0]), trimCorpusSpace(parts[1])
	leftNumeric := corpusExpressionValueType(left, dialect) == corpusValueNumeric
	rightNumeric := corpusExpressionValueType(right, dialect) == corpusValueNumeric
	return corpusIndexedStringMultiplicationExpression(src, dialect) || (corpusStringExpressionValue(left, dialect) && rightNumeric) || (leftNumeric && corpusStringExpressionValue(right, dialect))
}

func corpusIndexedStringMultiplicationExpression(src []byte, dialect format.Dialect) bool {
	parts := corpusTopLevelBinaryParts(corpusStripOuterParens(src), '*')
	if len(parts) != 2 {
		return false
	}
	left, right := trimCorpusSpace(parts[0]), trimCorpusSpace(parts[1])
	if !corpusLiteralStringIndex(left, dialect) || len(right) == 0 || printVNumericLiteralNeedsExact(src) || !graphicsNumericExpressionValid(right, false) || corpusExpressionHasNumericIdentifierGlue(right) || corpusExpressionLexicallyIncomplete(right) || corpusExpressionHasAssignmentOperator(right) || mandatoryMarkerIndex(right) >= 0 || bytes.IndexByte(right, 0) >= 0 || bytes.Contains(right, []byte("[[")) || corpusExpressionHasNestedNamedCall(right) {
		return false
	}
	if strings.ContainsAny(string(right), "\"',:@") || bytes.HasPrefix(right, []byte("++")) || bytes.HasPrefix(right, []byte("--")) {
		return false
	}
	return bytes.Equal(tokenFingerprintDialect(src, dialect), expressionFingerprintDialect(src, dialect))
}

func corpusIndexedStringFormExpressionSafe(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(trimCorpusSpace(src))
	if len(src) == 0 || printVNumericLiteralNeedsExact(src) || !corpusExpressionHasKnownStringIndex(src, dialect) || !graphicsNumericExpressionValid(src, true) || corpusExpressionHasAssignmentOperator(src) || corpusExpressionLexicallyIncomplete(src) || corpusExpressionHasAdjacentOperands(src, dialect) || corpusExpressionHasMalformedCall(src, dialect, true) || corpusExpressionHasNestedNamedCall(src) {
		return false
	}
	if bytes.IndexByte(src, 0) >= 0 || bytes.Contains(src, []byte("[[")) || bytes.Contains(src, []byte("@")) || bytes.Contains(src, []byte("'")) || mandatoryMarkerIndex(src) >= 0 {
		return false
	}
	parts := corpusTopLevelBinaryParts(src, '+')
	if len(parts) < 2 {
		return false
	}
	indexed := false
	for _, part := range parts {
		part = trimCorpusSpace(part)
		if corpusLiteralStringIndex(part, dialect) {
			indexed = true
		}
	}
	return indexed && bytes.Equal(tokenFingerprintDialect(src, dialect), expressionFingerprintDialect(src, dialect))
}

func corpusLiteralStringIndex(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(trimCorpusSpace(src))
	start := 0
	for start < len(src) && isFingerprintWord(src[start]) {
		start++
	}
	if start == 0 || !corpusStringBuiltin(string(src[:start]), dialect) {
		return false
	}
	for start < len(src) && corpusHalfSpace(src[start]) {
		start++
	}
	if start >= len(src) || src[start] != ':' {
		return false
	}
	index := trimCorpusSpace(src[start+1:])
	if len(index) == 0 {
		return false
	}
	for _, b := range index {
		if b < '0' || b > '9' {
			return false
		}
	}
	return true
}

func corpusExpressionValueType(src []byte, dialect format.Dialect) corpusValueType {
	src = trimCorpusSpace(src)
	value := corpusProvenValueType(src, dialect)
	if value != corpusValueUnknown {
		return value
	}
	if corpusStringIndexDeferredValue(src, dialect) {
		return corpusValueString
	}
	return corpusValueUnknown
}

func corpusStringIndexDeferredValue(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	start := 0
	for start < len(src) && isFingerprintWord(src[start]) {
		start++
	}
	if start == 0 || !corpusStringBuiltin(string(src[:start]), dialect) {
		return false
	}
	for start < len(src) && corpusHalfSpace(src[start]) {
		start++
	}
	if start >= len(src) || src[start] != ':' {
		return false
	}
	start++
	for start < len(src) && corpusHalfSpace(src[start]) {
		start++
	}
	if start >= len(src) {
		return false
	}
	end := corpusStringIndexEnd(src, start)
	if end != len(src) {
		return false
	}
	index := corpusStripOuterParens(src[start:end])
	if len(index) == 0 {
		return false
	}
	value := corpusProvenValueType(index, dialect)
	return value == corpusValueNumeric
}

func corpusConditionalMacroShapeDialect(src []byte, dialect format.Dialect) bool {
	quoted := byte(0)
	plus := false
	unknown := false
	wordStart := -1
	flushWord := func(end int) {
		if wordStart < 0 {
			return
		}
		word := trimCorpusSpace(src[wordStart:end])
		if len(word) != 0 && corpusProvenValueType(word, dialect) == corpusValueUnknown {
			unknown = true
		}
		wordStart = -1
	}
	for i := 0; i < len(src); i++ {
		if quoted != 0 {
			if src[i] == '\\' {
				i++
			} else if src[i] == quoted {
				quoted = 0
			}
			continue
		}
		if src[i] == '"' || src[i] == '\'' {
			flushWord(i)
			quoted = src[i]
			continue
		}
		if src[i] == '+' {
			flushWord(i)
			plus = true
			continue
		}
		if isFingerprintWord(src[i]) || src[i] >= 0x80 {
			if wordStart < 0 {
				wordStart = i
			}
			continue
		}
		flushWord(i)
	}
	flushWord(len(src))
	if plus {
		return unknown
	}
	fields := bytes.Fields(src)
	if len(fields) < 2 {
		return false
	}
	for _, field := range fields {
		if corpusProvenValueType(field, dialect) != corpusValueUnknown || !corpusPreprocessorCondition(field) {
			return false
		}
	}
	return true
}
