package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusCommandFieldTypesValid(command string, fields [][]byte, dialect format.Dialect, allowFullwidth bool) bool {
	if command == "SAVEVAR" && !corpusSAVEVARDestinationsValid(fields, dialect, allowFullwidth) {
		return false
	}
	for i, field := range fields {
		if allowFullwidth {
			field = normalizeFullwidthExpressionSpaces(field)
		}
		field = trimCorpusSpace(field)
		expected := corpusCommandFieldType(command, i, dialect)
		actual := corpusProvenValueType(field, dialect)
		if actual == corpusValueInvalid || expected != corpusValueUnknown && actual != corpusValueUnknown && expected != actual {
			return false
		}
	}
	return true
}

func corpusCommandFieldType(command string, index int, dialect format.Dialect) corpusValueType {
	switch command {
	case "BAR", "BARL", "SETCOLOR", "SETBGCOLOR", "TWAIT", "SWAPCHARA", "COPYCHARA",
		"ADDCHARA", "ADDSPCHARA", "ADDCOPYCHARA", "DELCHARA", "PICKUPCHARA", "TOOLTIP_SETCOLOR",
		"FONTSTYLE", "LOADDATA", "ASSERT", "TOOLTIP_SETDELAY", "TOOLTIP_SETDURATION",
		"AWAIT", "INPUTMOUSEKEY", "RANDOMIZE", "BREAKBUTTON", "SETBGMVOLUME", "SETSOUNDVOLUME",
		"TOOLTIP_SETFONTSIZE", "TOOLTIP_CUSTOM", "TOOLTIP_FORMAT", "TOOLTIP_IMG", "PRINTCPERLINE", "SAVENOS":
		return corpusValueNumeric
	case "SETFONT", "LOADCHARA", "LOADVAR", "PLAYBGM", "TOOLTIP_SETFONT", "PRINTSN", "PRINTFORMSN", "ARRAYCOPY":
		return corpusValueString
	case "SAVEDATA":
		if index == 1 {
			return corpusValueString
		}
		return corpusValueNumeric
	case "SAVECHARA":
		if index < 2 {
			return corpusValueString
		}
		return corpusValueNumeric
	case "SAVEVAR":
		if index < 2 {
			return corpusValueString
		}
	case "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC":
		if index == 0 {
			return corpusValueString
		}
	case "ARRAYREMOVE":
		if index > 0 {
			return corpusValueNumeric
		}
	case "ARRAYSHIFT":
		if index == 1 || index >= 3 {
			return corpusValueNumeric
		}
	case "ARRAYSORT":
		if index >= 2 {
			return corpusValueNumeric
		}
	case "HTML_TAGSPLIT":
		if index < 2 {
			return corpusValueString
		}
		return corpusValueNumeric
	case "HTML_PRINT":
		if index == 0 {
			return corpusValueString
		}
		if dialect == format.EMEE {
			return corpusValueNumeric
		}
	case "HTML_PRINT_ISLAND", "PLAYSOUND":
		if index == 0 {
			return corpusValueString
		}
		return corpusValueNumeric
	}
	return corpusValueUnknown
}

func corpusProvenValueType(src []byte, dialect format.Dialect) corpusValueType {
	src = corpusStripOuterParens(src)
	if corpusBuiltinStringRepetition(src, dialect) {
		return corpusValueString
	}
	if corpusQuotedStringExpression(src) {
		return corpusValueString
	}
	if bytes.HasPrefix(src, []byte(`@"`)) {
		if end, complete := quotedFormEndComplete(src, 0); complete && end == len(src) {
			return corpusValueString
		}
	}
	if bytes.HasPrefix(src, []byte(`\@`)) {
		_, _, end, ok := formConditional(src, 0)
		if ok && end+2 == len(src) {
			return corpusValueString
		}
	}
	if bytes.IndexByte(src, 0) >= 0 {
		return corpusValueUnknown
	}
	if value := corpusDirectBuiltinValueType(src, dialect); value != corpusValueUnknown {
		return value
	}
	if graphicsNumericField(src, false) && !graphicsNumericUnknown(src) {
		return corpusValueNumeric
	}
	return corpusValueUnknown
}

func corpusBuiltinStringRepetition(src []byte, dialect format.Dialect) bool {
	star := bytes.IndexByte(src, '*')
	if star < 0 || !corpusStringBuiltin(string(trimCorpusSpace(src[:star])), dialect) {
		return false
	}
	factor := star + 1
	for i := factor; i <= len(src); i++ {
		if i < len(src) && src[i] == '(' {
			end := matchingCallDelimiter(src, i, '(', ')')
			if end < 0 {
				return false
			}
			i = end
			continue
		}
		if i < len(src) && src[i] != '*' {
			if strings.ContainsRune("+-/%=&|!<>^~?#,:@\\\"'", rune(src[i])) {
				return false
			}
			continue
		}
		operand := corpusStripOuterParens(src[factor:i])
		if corpusDirectBuiltinValueType(operand, dialect) != corpusValueNumeric {
			if _, ok := corpusFormConstant(operand); !ok {
				return false
			}
		}
		factor = i + 1
	}
	return true
}

func corpusStripOuterParens(src []byte) []byte {
	src = trimCorpusSpace(src)
	if len(src) < 2 || src[0] != '(' {
		return src
	}
	if len(src) >= 128 {
		if pairs, ok := corpusOuterParenPairs(src); ok && pairs[0] == len(src)-1 {
			left, right := 1, pairs[0]
			for {
				for left < right && corpusHalfSpace(src[left]) {
					left++
				}
				for right > left && corpusHalfSpace(src[right-1]) {
					right--
				}
				if left >= right || src[left] != '(' {
					return src[left:right]
				}
				close := pairs[left]
				if close == 0 || close >= right {
					return src[left:right]
				}
				trailing := true
				for i := close + 1; i < right; i++ {
					if !corpusHalfSpace(src[i]) {
						trailing = false
						break
					}
				}
				if !trailing {
					return src[left:right]
				}
				left++
				right = close
			}
		}
	}
	for len(src) >= 2 && src[0] == '(' {
		end := matchingCallDelimiter(src, 0, '(', ')')
		if end != len(src)-1 {
			break
		}
		src = trimCorpusSpace(src[1:end])
	}
	return src
}

func corpusOuterParenPairs(src []byte) ([]int, bool) {
	pairs := make([]int, len(src))
	stack := make([]int, 0, 8)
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
			if i+1 < len(src) {
				i++
			}
		case ';':
			return nil, false
		case '(':
			stack = append(stack, i)
		case ')':
			if len(stack) == 0 {
				return nil, false
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			pairs[open] = i
		}
	}
	if len(stack) != 0 {
		return nil, false
	}
	return pairs, true
}

func corpusDirectBuiltinValueType(src []byte, dialect format.Dialect) corpusValueType {
	if bytes.IndexByte(src, 0) >= 0 {
		return corpusValueUnknown
	}
	if colon := bytes.IndexByte(src, ':'); colon >= 0 {
		name := string(trimCorpusSpace(src[:colon]))
		index := trimCorpusSpace(src[colon+1:])
		if !corpusStringBuiltin(name, dialect) || len(index) == 0 {
			return corpusValueUnknown
		}
		for _, b := range index {
			if b < '0' || b > '9' {
				return corpusValueUnknown
			}
		}
		return corpusValueString
	}
	hasNumeric, hasString := false, false
	for i := 0; i < len(src); {
		b := src[i]
		if b == '"' || b == '\'' || b == '(' || b == '[' || b == '@' || b == '\\' || b >= 0x80 {
			return corpusValueUnknown
		}
		if b >= '0' && b <= '9' {
			hasNumeric = true
			i++
			continue
		}
		if (b < 'A' || b > 'Z') && (b < 'a' || b > 'z') && b != '_' {
			i++
			continue
		}
		if (b == 'x' || b == 'X') && i > 0 && src[i-1] == '0' || (b == 'e' || b == 'E' || b == 'p' || b == 'P') && i > 0 && src[i-1] >= '0' && src[i-1] <= '9' {
			i++
			continue
		}
		end := i + 1
		for end < len(src) && isGraphicsIdentifierByte(src[end]) {
			end++
		}
		next := end
		for next < len(src) && corpusHalfSpace(src[next]) {
			next++
		}
		if next < len(src) && (src[next] == '(' || src[next] == '@') {
			return corpusValueUnknown
		}
		name := string(src[i:end])
		switch {
		case corpusStringBuiltin(name, dialect):
			hasString = true
		case len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z':
			hasNumeric = true
		case corpusNameKnown(corpusNumericBuiltinVariableSet, name):
			hasNumeric = true
		default:
			return corpusValueUnknown
		}
		i = end
	}
	if hasNumeric && hasString {
		return corpusValueInvalid
	}
	if hasString {
		return corpusValueString
	}
	if hasNumeric {
		return corpusValueNumeric
	}
	return corpusValueUnknown
}

func corpusKnownStringIndexNeedsExact(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	colon := bytes.IndexByte(src, ':')
	if colon <= 0 {
		return false
	}
	name := string(trimCorpusSpace(src[:colon]))
	if !corpusStringBuiltin(name, dialect) {
		return false
	}
	index := corpusStripOuterParens(src[colon+1:])
	if len(index) == 0 {
		return true
	}
	if len(index) == 1 && index[0] >= 'A' && index[0] <= 'Z' || corpusNameKnown(corpusNumericBuiltinVariableSet, string(index)) {
		return true
	}
	return corpusProvenValueType(index, dialect) == corpusValueNumeric
}

func corpusStringIndexInvalidForPercent(src []byte, dialect format.Dialect) bool {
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
	if start == len(src) {
		return true
	}
	end := corpusStringIndexEnd(src, start)
	if end != len(src) {
		return false
	}
	index := corpusStripOuterParens(src[start:end])
	if corpusMixedQuotedNumericExpressionNeedsExact(index, dialect) {
		return true
	}
	value := corpusProvenValueType(index, dialect)
	return value == corpusValueString || value == corpusValueInvalid
}

func corpusMixedQuotedNumericExpressionNeedsExact(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	parts := make([][]byte, 0, 2)
	start := 0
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
		switch src[i] {
		case '"', '\'':
			quoted = src[i]
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '+':
			if depth != 0 {
				continue
			}
			parts = append(parts, src[start:i])
			start = i + 1
		}
	}
	if len(parts) == 0 {
		return false
	}
	parts = append(parts, src[start:])
	hasString, hasNumeric := false, false
	for _, part := range parts {
		part = corpusStripOuterParens(part)
		if corpusQuotedStringExpression(part) {
			hasString = true
		} else if corpusProvenValueType(part, dialect) == corpusValueNumeric {
			hasNumeric = true
		} else {
			return false
		}
	}
	return hasString && hasNumeric
}

func corpusQuotedStringExpression(src []byte) bool {
	src = trimCorpusSpace(src)
	wantString := true
	for len(src) != 0 {
		src = bytes.TrimLeft(src, " \t")
		if len(src) == 0 {
			return !wantString
		}
		if wantString {
			if len(src) == 0 || src[0] != '"' {
				return false
			}
			end := printVQuotedEnd(src, 0)
			if end == 0 || end > len(src) || src[end-1] != '"' {
				return false
			}
			src, wantString = src[end:], false
			continue
		}
		if src[0] != '+' {
			return false
		}
		src, wantString = src[1:], true
	}
	return !wantString
}
