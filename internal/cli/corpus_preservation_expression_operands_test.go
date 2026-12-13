package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusExpressionHasAdjacentOperands(src []byte, dialect format.Dialect) bool {
	operand := false
	var operandKind uint8
	operandName := ""
	for i := 0; i < len(src); {
		if corpusHalfSpace(src[i]) {
			i++
			continue
		}
		switch src[i] {
		case '"', '\'':
			if operand && operandKind != 0 {
				return true
			}
			i = printVQuotedEnd(src, i)
			operand = true
			operandKind = 1
			operandName = ""
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
					if operand && operandKind != 0 {
						return true
					}
					i = end
					operand = true
					operandKind = 1
					operandName = ""
					continue
				}
			}
			operand = false
			operandKind = 0
			operandName = ""
			i++
		case '(', '[', '{':
			if operand && operandKind != 0 && (src[i] != '(' || operandName == "" || !corpusBuiltinMethod(operandName, dialect)) {
				return true
			}
			operand = false
			operandKind = 0
			operandName = ""
			i++
		case ')', ']', '}':
			operand = true
			operandKind = 0
			operandName = ""
			i++
		default:
			if isFingerprintWord(src[i]) || src[i] >= '0' && src[i] <= '9' {
				start := i
				i++
				for i < len(src) && (isFingerprintWord(src[i]) || src[i] >= '0' && src[i] <= '9') {
					i++
				}
				kind := uint8(0)
				if value := corpusExpressionValueType(src[start:i], dialect); value == corpusValueNumeric || value == corpusValueString {
					kind = 1
				}
				if operand && (operandKind != 0 || kind != 0) {
					return true
				}
				operand = true
				operandKind = kind
				operandName = string(src[start:i])
				continue
			}
			operand = false
			operandKind = 0
			operandName = ""
			i++
		}
	}
	return false
}

func corpusExpressionEndsWithOperator(src []byte) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 {
		return false
	}
	if len(src) >= 2 && (bytes.HasSuffix(src, []byte("++")) || bytes.HasSuffix(src, []byte("--"))) {
		return false
	}
	return strings.ContainsRune("+-*/%&|^=!?<>", rune(src[len(src)-1]))
}

func corpusExpressionHasDeferredOperand(src []byte, dialect format.Dialect) bool {
	for i := 0; i < len(src); {
		switch {
		case src[i] == 0:
			return corpusNulEmbeddedInIdentifier(src, i)
		case src[i] == '"' || src[i] == '\'':
			end := printVQuotedEnd(src, i)
			if end <= i || end > len(src) {
				return false
			}
			i = end
		case src[i] == '@' && i+1 < len(src) && src[i+1] == '"':
			end := quotedFormEnd(src, i)
			if end <= i+2 || end > len(src) {
				return false
			}
			return true
		case src[i] == '\\' && i+1 < len(src) && src[i+1] == '@':
			if _, _, _, ok := formConditional(src, i); ok {
				return true
			}
			i += 2
		case (src[i] > 0 && src[i] < 0x20 || src[i] == 0x7f) && isLHSIdentifierStart(src[i]):
			return true
		case isLHSIdentifierStart(src[i]) || src[i] >= '0' && src[i] <= '9':
			start := i
			i++
			for i < len(src) && isLHSIdentifierByte(src[i]) {
				if src[i] == 0 && !corpusNulEmbeddedInIdentifier(src, i) {
					break
				}
				i++
			}
			name := string(src[start:i])
			if corpusIdentifierTokenHasControl(src[start:i]) {
				return true
			}
			j := i
			for j < len(src) && corpusHalfSpace(src[j]) {
				j++
			}
			if j < len(src) && src[j] == '(' {
				if !corpusBuiltinMethod(name, dialect) {
					return true
				}
			} else if !corpusExpressionIdentifierKnown([]byte(name), dialect) {
				return true
			}
		default:
			i++
		}
	}
	return false
}

func corpusIdentifierTokenHasControl(src []byte) bool {
	for _, b := range src {
		if (b > 0 && b < 0x20 || b == 0x7f) && isLHSIdentifierStart(b) {
			return true
		}
	}
	return false
}

func corpusExpressionIdentifierKnown(src []byte, dialect format.Dialect) bool {
	for _, b := range src {
		if !isFingerprintWord(b) {
			return false
		}
	}
	return corpusProvenValueType(src, dialect) != corpusValueUnknown
}

func corpusExpressionHasKnownStringIndex(src []byte, dialect format.Dialect) bool {
	for i := 0; i < len(src); {
		if src[i] == '"' || src[i] == '\'' {
			end := printVQuotedEnd(src, i)
			if end <= i || end > len(src) {
				return false
			}
			i = end
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			end := quotedFormEnd(src, i)
			if end > i+2 && end <= len(src) {
				i = end
				continue
			}
		}
		if !isFingerprintWord(src[i]) {
			i++
			continue
		}
		start := i
		i++
		for i < len(src) && isFingerprintWord(src[i]) {
			i++
		}
		name := string(src[start:i])
		if !corpusStringBuiltin(name, dialect) {
			continue
		}
		j := i
		for j < len(src) && corpusHalfSpace(src[j]) {
			j++
		}
		if j >= len(src) || src[j] != ':' {
			continue
		}
		j++
		for j < len(src) && corpusHalfSpace(src[j]) {
			j++
		}
		end := corpusStringIndexEnd(src, j)
		if end <= j {
			return true
		}
		value := corpusProvenValueType(corpusStripOuterParens(src[j:end]), dialect)
		if value == corpusValueNumeric || value == corpusValueString || value == corpusValueInvalid {
			if corpusNestedNumericStringIndex(src, start, j, end, dialect) {
				i = end
				continue
			}
			return true
		}
		i = end
	}
	return false
}

func corpusNestedNumericStringIndex(src []byte, nameStart, indexStart, indexEnd int, dialect format.Dialect) bool {
	before := nameStart - 1
	for before >= 0 && corpusHalfSpace(src[before]) {
		before--
	}
	if before < 0 || src[before] != '(' {
		return false
	}
	open := before
	before--
	for before >= 0 && corpusHalfSpace(src[before]) {
		before--
	}
	if before < 0 || src[before] != ':' {
		callEnd := open
		callStart := callEnd
		for callStart > 0 && isFingerprintWord(src[callStart-1]) {
			callStart--
		}
		if open == nameStart-1 && callStart < callEnd {
			index := corpusStripOuterParens(src[indexStart:indexEnd])
			return len(index) != 0 && corpusProvenValueType(index, dialect) != corpusValueString && corpusProvenValueType(index, dialect) != corpusValueInvalid && graphicsNumericExpressionValid(index, dialect == format.EMEE)
		}
		return false
	}
	outerEnd := before
	before--
	if before >= 0 && src[before] == ')' {
		depth := 1
		before--
		for before >= 0 && depth > 0 {
			switch src[before] {
			case ')':
				depth++
			case '(':
				depth--
			}
			before--
		}
	}
	if before >= 0 && src[before] == ':' {
		outerEnd = before
		before--
	}
	for before >= 0 && isFingerprintWord(src[before]) {
		before--
	}
	outerNumeric := false
	for {
		end := outerEnd
		for end > 0 && corpusHalfSpace(src[end-1]) {
			end--
		}
		nameEnd := end
		nameStart := nameEnd
		for nameStart > 0 && isFingerprintWord(src[nameStart-1]) {
			nameStart--
		}
		if nameStart == nameEnd {
			break
		}
		if corpusNameKnown(corpusNumericBuiltinVariableSet, string(src[nameStart:nameEnd])) {
			outerNumeric = true
			break
		}
		if nameStart == 0 || src[nameStart-1] != ':' {
			break
		}
		outerEnd = nameStart - 1
	}
	if !outerNumeric {
		return false
	}
	index := corpusStripOuterParens(src[indexStart:indexEnd])
	return len(index) != 0 && corpusProvenValueType(index, dialect) != corpusValueString && corpusProvenValueType(index, dialect) != corpusValueInvalid && graphicsNumericExpressionValid(index, dialect == format.EMEE)
}

func corpusExpressionHasInvalidStringIndex(src []byte, dialect format.Dialect) bool {
	for i := 0; i < len(src); {
		if src[i] == '"' || src[i] == '\'' {
			end := printVQuotedEnd(src, i)
			if end <= i || end > len(src) {
				return false
			}
			i = end
			continue
		}
		if !isFingerprintWord(src[i]) {
			i++
			continue
		}
		start := i
		i++
		for i < len(src) && isFingerprintWord(src[i]) {
			i++
		}
		if !corpusStringBuiltin(string(src[start:i]), dialect) {
			continue
		}
		j := i
		for j < len(src) && corpusHalfSpace(src[j]) {
			j++
		}
		if j >= len(src) || src[j] != ':' {
			continue
		}
		j++
		for j < len(src) && corpusHalfSpace(src[j]) {
			j++
		}
		end := corpusStringIndexEnd(src, j)
		if end <= j {
			return true
		}
		value := corpusProvenValueType(corpusStripOuterParens(src[j:end]), dialect)
		if value == corpusValueString || value == corpusValueInvalid {
			return true
		}
		i = end
	}
	return false
}

func corpusStandaloneStringIndex(src []byte, dialect format.Dialect) bool {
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
	start++
	for start < len(src) && corpusHalfSpace(src[start]) {
		start++
	}
	end := corpusStringIndexEnd(src, start)
	if end != len(src) {
		return false
	}
	value := corpusProvenValueType(corpusStripOuterParens(src[start:end]), dialect)
	return value != corpusValueString && value != corpusValueInvalid
}

func corpusStringIndexEnd(src []byte, start int) int {
	if start >= len(src) {
		return start
	}
	if src[start] == '"' || src[start] == '\'' {
		return printVQuotedEnd(src, start)
	}
	if src[start] == '@' && start+1 < len(src) && src[start+1] == '"' {
		return quotedFormEnd(src, start)
	}
	if src[start] == '\\' && start+1 < len(src) && src[start+1] == '@' {
		if _, _, end, ok := formConditional(src, start); ok {
			return end + 2
		}
		return len(src)
	}
	if src[start] == '(' || src[start] == '[' {
		stack := []byte{src[start]}
		for i := start + 1; i < len(src); {
			switch src[i] {
			case '"', '\'':
				end := printVQuotedEnd(src, i)
				if end <= i {
					return len(src)
				}
				i = end
				continue
			case '@':
				if i+1 < len(src) && src[i+1] == '"' {
					end := quotedFormEnd(src, i)
					if end <= i+2 {
						return len(src)
					}
					i = end
					continue
				}
			case '\\':
				if i+1 < len(src) && src[i+1] == '@' {
					_, _, end, ok := formConditional(src, i)
					if !ok {
						return len(src)
					}
					i = end + 2
					continue
				}
			case '(', '[':
				stack = append(stack, src[i])
			case ')', ']':
				if len(stack) == 0 || (src[i] == ')' && stack[len(stack)-1] != '(') || (src[i] == ']' && stack[len(stack)-1] != '[') {
					return len(src)
				}
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					return i + 1
				}
			}
			i++
		}
		return len(src)
	}
	for i := start; i < len(src); i++ {
		if corpusHalfSpace(src[i]) || strings.ContainsRune("+-*/%&|^=!?<>,)]}", rune(src[i])) {
			return i
		}
		if src[i] == '"' || src[i] == '\'' {
			end := printVQuotedEnd(src, i)
			if end <= i {
				return len(src)
			}
			i = end - 1
		}
	}
	return len(src)
}

func corpusExpressionHasAssignmentOperator(src []byte) bool {
	quoted := byte(0)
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
			quoted = src[i]
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
				i = end - 1
			}
			continue
		}
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			if _, _, end, ok := formConditional(src, i); ok {
				i = end + 1
			}
			continue
		}
		if src[i] != '=' {
			continue
		}
		if i > 0 && strings.ContainsRune("<>=!", rune(src[i-1])) || i+1 < len(src) && src[i+1] == '=' {
			continue
		}
		return true
	}
	return false
}

func corpusConditionHasComparison(src []byte) bool {
	quoted := byte(0)
	depth := 0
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
			quoted = src[i]
			continue
		}
		switch src[i] {
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case '=', '!', '<', '>':
			if depth == 0 {
				return true
			}
		}
	}
	return false
}
