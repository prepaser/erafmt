package cli

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func formFingerprint(src []byte) []byte {
	return formFingerprintDialect(src, format.CommonDialect)
}

func formFingerprintDialect(src []byte, dialect format.Dialect) []byte {
	var out bytes.Buffer
	formFingerprintIntoDialect(&out, src, dialect)
	return out.Bytes()
}

func formFingerprintIntoDialect(out *bytes.Buffer, src []byte, dialect format.Dialect) {
	if nul := corpusFormNulBoundary(src); nul >= 0 {
		formFingerprintIntoDialect(out, src[:nul], dialect)
		out.WriteByte('N')
		fmt.Fprintf(out, "%d:", len(src)-nul)
		out.Write(src[nul:])
		return
	}
	literal := 0
	flush := func(end int) {
		if end <= literal {
			return
		}
		out.WriteByte('L')
		fmt.Fprintf(out, "%d:", end-literal)
		out.Write(src[literal:end])
	}
	for i := 0; i < len(src); {
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			question, hash, end, ok := formConditional(src, i)
			if ok {
				flush(i)
				out.WriteByte('C')
				if formConditionalNeedsExactDialect(src[i:end+2], dialect) {
					condition := src[i+2 : question]
					out.WriteByte('R')
					fmt.Fprintf(out, "%d:", len(condition))
					out.Write(condition)
				} else {
					out.Write(tokenFingerprintDialect(src[i+2:question], dialect))
				}
				out.WriteByte('?')
				if hash >= 0 {
					formFingerprintIntoDialect(out, src[question+1:hash], dialect)
					out.WriteByte('#')
					formFingerprintIntoDialect(out, src[hash+1:end], dialect)
				} else {
					formFingerprintIntoDialect(out, src[question+1:end], dialect)
				}
				out.WriteString("\\@")
				i = end + 2
				literal = i
				continue
			}
		}
		if src[i] == '\\' && i+1 < len(src) {
			i += 2
			continue
		}
		if src[i] != '{' && src[i] != '%' {
			i++
			continue
		}
		close := src[i]
		end := formIslandEnd(src, i, close)
		if end < 0 {
			i++
			continue
		}
		flush(i)
		out.WriteByte('P')
		out.WriteByte(src[i])
		island := src[i+1 : end]
		if formIslandNeedsExactDialect(island, close, false, dialect) {
			out.WriteByte('R')
			fmt.Fprintf(out, "%d:", len(island))
			out.Write(island)
		} else {
			out.Write(tokenFingerprintDialect(island, dialect))
		}
		out.WriteByte(close)
		i = end + 1
		literal = i
	}
	flush(len(src))
}

func formIslandNeedsExactDialect(island []byte, close byte, allowFullwidth bool, dialect format.Dialect) bool {
	if bytes.Contains(island, []byte(";!;")) || bytes.Contains(island, []byte("[[")) {
		return true
	}
	candidate := island
	if allowFullwidth {
		candidate = normalizeFullwidthExpressionBodyDialect(candidate, dialect)
	}
	candidate = bytes.ReplaceAll(candidate, []byte("\r"), []byte(" "))
	candidate = bytes.ReplaceAll(candidate, []byte("\n"), []byte(" "))
	candidate = trimCorpusSpace(candidate)
	if len(candidate) == 0 {
		return true
	}
	if bytes.IndexByte(candidate, 0) < 0 && printVHasNumericIdentifierBoundary(candidate) && !corpusNumericIdentifierBoundarySafe(candidate) {
		return true
	}
	if corpusFormIncrementReadOnly(candidate) {
		return true
	}
	if index, operator := assignmentOperator(candidate); index >= 0 && !(operator == 2 && bytes.Equal(candidate[index:index+operator], []byte("=="))) {
		return true
	}
	if close == '%' {
		fields := splitFingerprintFields(candidate, topLevelCommas(candidate))
		if len(fields) > 3 {
			return true
		}
		if len(fields) > 1 && len(trimCorpusSpace(fields[len(fields)-1])) == 0 {
			fields = fields[:len(fields)-1]
		}
		if len(fields) == 0 {
			return true
		}
		if corpusExpressionHasKnownStringIndex(fields[0], dialect) && !corpusStandaloneStringIndex(fields[0], dialect) && !corpusPercentQuotedStringIndexAllowed(fields[0], dialect) && !corpusPercentStringMultiplicationExpression(fields[0], dialect) && !corpusIndexedStringCallExpressionSafe(fields[0], dialect) && !corpusIndexedStringFormExpressionSafe(fields[0], dialect) && !corpusStringConcatenationExpression(fields[0], dialect) && !corpusExpressionHasDeferredOperand(fields[0], dialect) {
			return true
		}
		if corpusMixedQuotedNumericExpressionNeedsExact(fields[0], dialect) {
			return true
		}
		if corpusPercentMixedExpressionNeedsExact(fields[0], dialect) {
			return true
		}
		if corpusStringIndexInvalidForPercent(fields[0], dialect) && !corpusPercentQuotedStringIndexAllowed(fields[0], dialect) {
			return true
		}
		if corpusComparisonExpressionValid(fields[0], dialect) && corpusComparisonExpressionHasKnownOperands(fields[0], dialect) {
			return true
		}
		deferredStringMultiplication := corpusPercentStringMultiplicationExpression(fields[0], dialect)
		if len(fields) == 1 {
			if deferredStringMultiplication {
				return false
			}
			value := corpusProvenValueType(fields[0], dialect)
			if value == corpusValueNumeric || value == corpusValueInvalid {
				return true
			}
			if conditional := bytes.Index(fields[0], []byte(`\@`)); conditional >= 0 {
				if _, _, end, ok := formConditional(fields[0], conditional); ok && end+2 == len(fields[0]) {
					return false
				}
			}
			return !corpusNumericIdentifierBoundarySafe(fields[0]) && !graphicsNumericExpressionValid(fields[0], true) && !corpusOpaqueExpressionShape(fields[0]) && !corpusOpaqueUnknownMacroShapeDialect(fields[0], dialect)
		}
		firstValue := corpusProvenValueType(fields[0], dialect)
		if !graphicsStringFieldMode(fields[0], dialect) && firstValue != corpusValueUnknown && !deferredStringMultiplication {
			return true
		}
		firstString := firstValue == corpusValueString
		if len(fields) > 1 {
			width := trimCorpusSpace(fields[1])
			if corpusStringIndexInvalidForPercent(width, dialect) || (corpusExpressionHasKnownStringIndex(width, dialect) && !corpusStandaloneStringIndex(width, dialect)) || corpusPercentMixedExpressionNeedsExact(width, dialect) {
				return true
			}
			if len(width) == 0 || !graphicsNumericExpressionValid(width, false) {
				if corpusNumericIdentifierBoundarySafe(width) {
					return false
				}
				if corpusOpaqueUnknownMacroShapeDialect(width, dialect) || bytes.Contains(width, []byte{'"'}) && firstValue == corpusValueUnknown {
					return false
				}
				return true
			}
			if len(fields) == 3 {
				if corpusStringIndexInvalidForPercent(fields[2], dialect) {
					return true
				}
				return formAlignmentNeedsExact(fields[2], dialect, firstString || firstValue == corpusValueNumeric && corpusProvenValueType(width, dialect) == corpusValueNumeric)
			}
		}
		return false
	}
	fields := splitFingerprintFields(candidate, topLevelCommas(candidate))
	if len(fields) > 3 {
		return true
	}
	if len(fields) > 1 && len(trimCorpusSpace(fields[len(fields)-1])) == 0 {
		fields = fields[:len(fields)-1]
	}
	if len(fields) == 0 {
		return true
	}
	first := trimCorpusSpace(fields[0])
	if corpusKnownStringIndexNeedsExact(first, dialect) {
		return true
	}
	if corpusExpressionHasKnownStringIndex(first, dialect) && !corpusStandaloneStringIndex(first, dialect) && !corpusComparisonExpressionValid(first, dialect) && !corpusIndexedStringCallExpressionSafe(first, dialect) && !corpusIndexedStringFormExpressionSafe(first, dialect) && !corpusExpressionHasDeferredOperand(first, dialect) {
		return true
	}
	if len(first) == 0 || !corpusNumericIdentifierBoundarySafe(first) && !graphicsNumericExpressionValid(first, false) && !corpusComparisonExpressionValid(first, dialect) && !corpusOpaqueUnknownMacroShapeDialect(first, dialect) && !corpusExpressionHasDeferredOperand(first, dialect) {
		return true
	}
	firstValue := corpusProvenValueType(first, dialect)
	if firstValue == corpusValueString || firstValue == corpusValueInvalid {
		return true
	}
	firstNumeric := firstValue == corpusValueNumeric
	if len(fields) == 1 {
		return false
	}
	width := trimCorpusSpace(fields[1])
	if firstNumeric && corpusKnownStringIndexNeedsExact(width, dialect) {
		return true
	}
	if len(width) == 0 || !graphicsNumericExpressionValid(width, false) {
		if corpusNumericIdentifierBoundarySafe(width) {
			return false
		}
		if corpusOpaqueUnknownMacroShapeDialect(width, dialect) {
			return false
		}
		if !corpusKnownMixedExpressionNeedsExact(width, dialect) && corpusExpressionHasDeferredOperand(width, dialect) {
			return false
		}
		if bytes.Contains(width, []byte{'"'}) || bytes.Contains(width, []byte{'\''}) {
			return firstNumeric
		}
		return true
	}
	if formWidthNeedsExactDialect(first, width, dialect) {
		return true
	}
	if len(fields) == 3 {
		return formAlignmentNeedsExact(fields[2], dialect, firstNumeric && corpusProvenValueType(width, dialect) == corpusValueNumeric)
	}
	return false
}

func corpusPercentQuotedStringIndexAllowed(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(trimCorpusSpace(src))
	start := 0
	for start < len(src) && isFingerprintWord(src[start]) {
		start++
	}
	if start == 0 {
		return false
	}
	name := string(src[:start])
	if !corpusNameKnown(corpusPercentQuotedStringIndexBuiltinSet, name) || !corpusStringBuiltin(name, dialect) {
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
	return start < end && end == len(src) && src[start] == '"' && end > start+1 && src[end-1] == '"'
}

func corpusOpaqueExpressionShape(src []byte) bool {
	depth := 0
	quoted := byte(0)
	call := false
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
		case '(':
			depth++
			call = true
		case ')':
			if depth == 0 {
				return false
			}
			depth--
		case '{', '%':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end
			}
		}
	}
	return call && quoted == 0 && depth == 0
}

func corpusOpaqueUnknownMacroShapeDialect(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 {
		return false
	}
	fields := bytes.Fields(src)
	if len(fields) == 1 && bytes.HasSuffix(fields[0], []byte{'+'}) {
		word := bytes.TrimSuffix(fields[0], []byte{'+'})
		return bareIdentifier(word) && corpusProvenValueType(word, dialect) == corpusValueUnknown
	}
	if len(fields) == 2 && bytes.Equal(fields[1], []byte("+")) {
		return bareIdentifier(fields[0]) && corpusProvenValueType(fields[0], dialect) == corpusValueUnknown
	}
	if len(fields) < 2 {
		return false
	}
	for _, field := range fields {
		if !bareIdentifier(field) || corpusProvenValueType(field, dialect) != corpusValueUnknown || !corpusPreprocessorCondition(field) {
			return false
		}
	}
	return true
}

func formWidthNeedsExactDialect(first, width []byte, dialect format.Dialect) bool {
	if corpusProvenValueType(first, dialect) != corpusValueNumeric {
		return false
	}
	width = trimCorpusSpace(width)
	value, ok := corpusFormConstant(width)
	if !ok && corpusFormConstantShape(width) {
		return true
	}
	return ok && int32(uint32(value)) < 0
}

func corpusFormIncrementReadOnly(src []byte) bool {
	src = trimCorpusSpace(src)
	if len(src) < 3 {
		return false
	}
	if bytes.HasPrefix(src, []byte("++")) || bytes.HasPrefix(src, []byte("--")) {
		src = trimCorpusSpace(src[2:])
	} else if bytes.HasSuffix(src, []byte("++")) || bytes.HasSuffix(src, []byte("--")) {
		src = trimCorpusSpace(src[:len(src)-2])
	} else {
		return false
	}
	if len(src) == 0 || !isGraphicsIdentifierByte(src[0]) {
		return false
	}
	end := 1
	for end < len(src) && isGraphicsIdentifierByte(src[end]) {
		end++
	}
	return end == len(src) && corpusNameKnown(corpusReadOnlyBuiltinVariableSet, string(src))
}

func corpusFormConstantShape(src []byte) bool {
	if _, ok := corpusConstantLex(src); ok {
		return corpusFormConstantHasEmptyGroup(src)
	}
	hex := false
	for i := 0; i < len(src); i++ {
		b := src[i]
		switch {
		case b == ' ' || b == '\t' || b == '(' || b == ')' || strings.ContainsRune("+-*/%&|^~!?<>=#", rune(b)):
		case b >= '0' && b <= '9':
		case (b == 'x' || b == 'X') && i > 0 && src[i-1] == '0':
			hex = true
		case hex && b >= 'A' && b <= 'F' || hex && b >= 'a' && b <= 'f':
		case (b == 'e' || b == 'E' || b == 'p' || b == 'P') && i > 0 && src[i-1] >= '0' && src[i-1] <= '9':
		default:
			return false
		}
	}
	return true
}

func corpusFormConstantHasEmptyGroup(src []byte) bool {
	for i := 0; i < len(src); i++ {
		if src[i] != '(' {
			continue
		}
		i++
		for i < len(src) && corpusHalfSpace(src[i]) {
			i++
		}
		if i < len(src) && src[i] == ')' {
			return true
		}
	}
	return false
}

func formAlignmentNeedsExact(src []byte, dialect format.Dialect, firstNumeric bool) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 {
		return true
	}
	if !graphicsNumericExpressionValid(src, true) && !graphicsStringFieldMode(src, dialect) {
		return true
	}
	end := 0
	for end < len(src) && isGraphicsIdentifierByte(src[end]) {
		end++
	}
	if end == 0 {
		return true
	}
	name := string(src[:end])
	if (strings.EqualFold(name, "LEFT") || strings.EqualFold(name, "RIGHT")) && len(trimCorpusSpace(src[end:])) != 0 {
		return true
	}
	if firstNumeric && (corpusNameKnown(corpusCharacterBuiltinVariableSet, name) || corpusNameKnown(corpusReadOnlyBuiltinVariableSet, name) || corpusNameKnown(corpusNumericBuiltinVariableSet, name)) {
		return true
	}
	if firstNumeric && corpusStringBuiltin(name, dialect) {
		return corpusStringIndexInvalidForPercent(src, dialect)
	}
	return false
}

func formConditional(src []byte, start int) (question, hash, end int, ok bool) {
	if start+1 >= len(src) || src[start] != '\\' || src[start+1] != '@' {
		return 0, 0, 0, false
	}
	question = formConditionalDelimiter(src, start+2, '?')
	if question < 0 {
		return 0, 0, 0, false
	}
	hash = formConditionalBranchDelimiter(src, question+1, '#')
	if hash < 0 {
		end = formConditionalBranchEnd(src, question+1)
	} else {
		end = formConditionalBranchEnd(src, hash+1)
	}
	if end < 0 {
		return 0, 0, 0, false
	}
	return question, hash, end, true
}

func formConditionalDelimiter(src []byte, start int, delimiter byte) int {
	quoted := byte(0)
	depth := 0
	for i := start; i < len(src); i++ {
		if quoted != 0 {
			if src[i] == '\\' {
				i++
			} else if src[i] == quoted {
				quoted = 0
			}
			continue
		}
		if src[i] == '"' {
			quoted = src[i]
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			end := quotedFormEnd(src, i)
			if end > i+2 && end <= len(src) {
				i = end - 1
			}
			continue
		}
		if src[i] == '\\' {
			i++
			continue
		}
		if src[i] == '[' && i+1 < len(src) && src[i+1] == '[' {
			if end := bytes.Index(src[i+2:], []byte("]]")); end >= 0 {
				i += end + 3
			}
			continue
		}
		switch src[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 && src[i] == delimiter {
				return i
			}
		}
	}
	return -1
}

func formConditionalBranchDelimiter(src []byte, start int, delimiter byte) int {
	for i := start; i < len(src); {
		if src[i] == delimiter {
			return i
		}
		if src[i] == '\\' {
			if i+1 >= len(src) {
				return -1
			}
			if src[i+1] == '@' {
				return -1
			}
			i += 2
			continue
		}
		if src[i] == '%' || src[i] == '{' {
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end + 1
				continue
			}
			return -1
		}
		i++
	}
	return -1
}

func formConditionalBranchEnd(src []byte, start int) int {
	for i := start; i < len(src); {
		if src[i] == '\\' {
			if i+1 >= len(src) {
				return -1
			}
			if src[i+1] == '@' {
				return i
			}
			i += 2
			continue
		}
		if src[i] == '%' || src[i] == '{' {
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end + 1
				continue
			}
			return -1
		}
		i++
	}
	return -1
}

func normalizeFullwidthFormPayload(src []byte) []byte {
	return normalizeFullwidthFormPayloadDialect(src, format.CommonDialect)
}

func normalizeFullwidthFormPayloadDialect(src []byte, dialect format.Dialect) []byte {
	if nul := corpusFormNulBoundary(src); nul >= 0 {
		return append(normalizeFullwidthFormPayloadDialect(src[:nul], dialect), src[nul:]...)
	}
	out := make([]byte, 0, len(src))
	literal := 0
	flush := func(end int) {
		if end > literal {
			out = append(out, src[literal:end]...)
		}
	}
	for i := 0; i < len(src); {
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			_, _, end, ok := formConditional(src, i)
			if ok {
				flush(i)
				out = append(out, normalizeFullwidthConditionalDialect(src[i:end+2], dialect)...)
				i = end + 2
				literal = i
				continue
			}
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			end := quotedFormEnd(src, i)
			if end > i+2 && end <= len(src) {
				flush(i)
				out = append(out, normalizeFullwidthFormAtomDialect(src[i:end], dialect)...)
				i = end
				literal = i
				continue
			}
		}
		if src[i] == '\\' && i+1 < len(src) {
			i += 2
			continue
		}
		if src[i] != '{' && src[i] != '%' {
			i++
			continue
		}
		end := formIslandEnd(src, i, src[i])
		if end < 0 {
			i++
			continue
		}
		flush(i)
		out = append(out, src[i])
		island := src[i+1 : end]
		if formIslandNeedsExactDialect(island, src[i], true, dialect) {
			out = append(out, island...)
		} else {
			out = append(out, normalizeFullwidthExpressionBodyDialect(island, dialect)...)
		}
		out = append(out, src[end])
		i = end + 1
		literal = i
	}
	flush(len(src))
	return out
}

func isPrintFormsCommand(command string) bool {
	switch command {
	case "PRINTFORMS", "PRINTFORMSL", "PRINTFORMSW", "PRINTFORMSK", "PRINTFORMSKL", "PRINTFORMSKW", "PRINTFORMSD", "PRINTFORMSDL", "PRINTFORMSDW", "PRINTSINGLEFORMS", "PRINTSINGLEFORMSK", "PRINTSINGLEFORMSD":
		return true
	default:
		return false
	}
}

func printFormsLiteralFingerprintDialect(tail []byte, dialect format.Dialect) ([]byte, bool) {
	start := 0
	for start < len(tail) && (tail[start] == ' ' || tail[start] == '\t') {
		start++
	}
	if start == 0 || start >= len(tail) || tail[start] != '"' {
		return nil, false
	}
	end := printVQuotedEnd(tail, start)
	if end <= start+1 || end > len(tail) || tail[end-1] != '"' {
		return nil, false
	}
	inner := tail[start+1 : end-1]
	if bytes.Contains(inner, []byte("[[")) || bytes.IndexByte(inner, '\\') >= 0 {
		return nil, false
	}
	for i := end; i < len(tail); i++ {
		if tail[i] != ' ' && tail[i] != '\t' && tail[i] != ';' {
			return nil, false
		}
		if tail[i] == ';' {
			break
		}
	}
	var out bytes.Buffer
	out.WriteByte(' ')
	out.WriteByte('"')
	if mandatoryMarkerIndex(tail[end:]) >= 0 {
		out.WriteByte('R')
		fmt.Fprintf(&out, "%d:", len(inner))
		out.Write(inner)
	} else {
		out.Write(formFingerprintDialect(inner, dialect))
	}
	out.WriteByte('"')
	rest := tail[end:]
	comment := bytes.IndexByte(rest, ';')
	if comment >= 0 {
		out.WriteByte(' ')
		out.Write(commentFingerprint(rest[comment:]))
	} else {
		out.Write(bytes.TrimRight(rest, " \t"))
	}
	return out.Bytes(), true
}

func directSTRFORMLiteralFingerprint(tail []byte, allowFullwidth bool) ([]byte, bool) {
	return directSTRFORMLiteralFingerprintDialect(tail, allowFullwidth, format.CommonDialect)
}

func directSTRFORMLiteralFingerprintDialect(tail []byte, allowFullwidth bool, dialect format.Dialect) ([]byte, bool) {
	if allowFullwidth {
		tail = normalizeFullwidthPrintFormsTailDialect(tail, dialect)
	}
	return printFormsLiteralFingerprintDialect(tail, dialect)
}

func printFormsTailOpaque(tail []byte) bool {
	start := 0
	for start < len(tail) && (tail[start] == ' ' || tail[start] == '\t') {
		start++
	}
	if start >= len(tail) || tail[start] != '"' {
		return false
	}
	end := printVQuotedEnd(tail, start)
	if end <= start+1 || end > len(tail) || tail[end-1] != '"' {
		return true
	}
	return bytes.Contains(tail[start+1:end-1], []byte("\\")) || mandatoryMarkerIndex(tail[end:]) >= 0
}

func formConditionalNeedsExactDialect(src []byte, dialect format.Dialect) bool {
	question, _, end, ok := formConditional(src, 0)
	if !ok || end+2 != len(src) {
		return true
	}
	condition := normalizeFullwidthExpressionBodyDialect(src[2:question], dialect)
	return !corpusConditionalConditionValidDialect(condition, dialect)
}

func corpusConditionalConditionValidDialect(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(src)
	if len(src) == 0 {
		return false
	}
	if corpusExpressionHasKnownStringIndex(src, dialect) && !corpusStandaloneStringIndex(src, dialect) && !corpusExpressionHasDeferredOperand(src, dialect) && !corpusComparisonExpressionValid(src, dialect) && !corpusIndexedStringCallExpressionSafe(src, dialect) && !(corpusConditionHasComparison(src) && !corpusKnownMixedExpressionNeedsExact(src, dialect) && !corpusExpressionHasInvalidStringIndex(src, dialect)) {
		return false
	}
	if corpusKnownMixedExpressionNeedsExact(src, dialect) && !corpusComparisonExpressionValid(src, dialect) {
		return false
	}
	if graphicsNumericExpressionValid(src, false) {
		return corpusProvenValueType(src, dialect) != corpusValueString
	}
	if corpusExpressionHasDeferredOperand(src, dialect) {
		return true
	}
	if graphicsNumericExpressionValid(src, true) && corpusConditionHasComparison(src) {
		return true
	}
	return corpusConditionalMacroShapeDialect(src, dialect)
}

func normalizeFullwidthPrintFormsTail(tail []byte) []byte {
	return normalizeFullwidthPrintFormsTailDialect(tail, format.CommonDialect)
}

func normalizeFullwidthPrintFormsTailDialect(tail []byte, dialect format.Dialect) []byte {
	start := 0
	for start < len(tail) {
		if tail[start] == ' ' || tail[start] == '\t' {
			start++
			continue
		}
		if bytes.HasPrefix(tail[start:], []byte("\xE3\x80\x80")) {
			start += 3
			continue
		}
		break
	}
	if start >= len(tail) || tail[start] != '"' {
		return normalizeFullwidthExpressionSpacesDialect(tail, dialect)
	}
	end := printVQuotedEnd(tail, start)
	if end <= start+1 || end > len(tail) || tail[end-1] != '"' {
		return normalizeFullwidthFormPayloadDialect(tail, dialect)
	}
	out := append(normalizeFullwidthExpressionBodyDialect(tail[:start], dialect), '"')
	out = append(out, normalizeFullwidthFormPayloadDialect(tail[start+1:end-1], dialect)...)
	out = append(out, '"')
	rest := tail[end:]
	gap := 0
	for gap < len(rest) {
		if rest[gap] == ' ' || rest[gap] == '\t' {
			gap++
			continue
		}
		if bytes.HasPrefix(rest[gap:], []byte("\xE3\x80\x80")) {
			gap += 3
			continue
		}
		break
	}
	if gap < len(rest) && rest[gap] == ';' {
		out = append(out, ' ')
		return append(out, rest[gap:]...)
	}
	if gap < len(rest) {
		return normalizeFullwidthExpressionSpacesDialect(tail, dialect)
	}
	return append(out, normalizeFullwidthExpressionSpacesDialect(rest, dialect)...)
}

func normalizeFullwidthFormAtom(src []byte) []byte {
	return normalizeFullwidthFormAtomDialect(src, format.CommonDialect)
}

func normalizeFullwidthFormAtomDialect(src []byte, dialect format.Dialect) []byte {
	end, complete := quotedFormEndComplete(src, 0)
	if !complete || end != len(src) || end < 3 || bytes.Contains(src[2:end-1], []byte("\\")) {
		return append([]byte(nil), src...)
	}
	out := append([]byte{'@', '"'}, normalizeFullwidthFormPayloadDialect(src[2:end-1], dialect)...)
	return append(out, '"')
}

func normalizeFullwidthConditionalDialect(src []byte, dialect format.Dialect) []byte {
	question, hash, end, ok := formConditional(src, 0)
	if !ok || end+2 != len(src) {
		return append([]byte(nil), src...)
	}
	condition := src[2:question]
	if !formConditionalNeedsExactDialect(src, dialect) {
		condition = normalizeFullwidthExpressionBodyDialect(condition, dialect)
	}
	out := append([]byte{'\\', '@'}, condition...)
	out = append(out, '?')
	if hash >= 0 {
		out = append(out, normalizeFullwidthFormPayloadDialect(src[question+1:hash], dialect)...)
		out = append(out, '#')
		out = append(out, normalizeFullwidthFormPayloadDialect(src[hash+1:end], dialect)...)
	} else {
		out = append(out, normalizeFullwidthFormPayloadDialect(src[question+1:end], dialect)...)
	}
	return append(out, '\\', '@')
}
