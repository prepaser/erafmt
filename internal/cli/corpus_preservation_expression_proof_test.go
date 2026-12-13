package cli

import (
	"bytes"

	"github.com/prepaser/erafmt/internal/format"
)

func corpusStatementTailNeedsExact(command string, tail []byte, dialect format.Dialect, allowFullwidth bool) bool {
	if !corpusStatementUsesExpressionProof(command, dialect) {
		return false
	}
	if command == "TIMES" && timesOverflowCoefficientSafe(tail, allowFullwidth) {
		return false
	}
	printV := isPrintVCommandDialect(command, dialect)
	if printV {
		var complete bool
		tail, complete = printVExpressionProofSource(tail)
		if !complete {
			return true
		}
	}
	comment := corpusCommandCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	if allowFullwidth {
		code = normalizeFullwidthExpressionSpacesDialect(code, dialect)
	}
	if corpusNulBoundaryExpressionSafe(code, dialect) {
		return false
	}
	if printV {
		if printVNumericLiteralNeedsExact(code) {
			return true
		}
		if corpusExpressionLexicallyIncomplete(code) {
			return true
		}
		if printVBoundaryPrefixNeedsExact(code, dialect) {
			return true
		}
	}
	fields := splitFingerprintFields(code, topLevelCommas(code))
	if len(fields) == 0 {
		return false
	}
	expectedNumeric := command == "SETCOLOR" || command == "SETBGCOLOR"
	deferFields := printV
	deferredField := false
	for index, field := range fields {
		if len(trimCorpusSpace(field)) == 0 {
			continue
		}
		if deferFields {
			if deferredField {
				continue
			}
			if corpusExpressionHasDeferredOperand(trimCorpusSpace(field), dialect) {
				deferredField = true
				continue
			}
		}
		if corpusExpressionNeedsExact(field, dialect, expectedNumeric, corpusCommandAllowsStringMultiplication(command, index, dialect), corpusCommandFieldType(command, index, dialect) == corpusValueString) {
			return true
		}
	}
	return false
}

func corpusStatementUsesExpressionProof(command string, dialect format.Dialect) bool {
	return command == "TIMES" || command == "PRINTVN" || command == "PRINTSN" || isPrintVCommand(command) || isExpressionCommand(command) || isExpressionLikeCommand(command) || isMixedExpressionCommand(command) || isArrayCommand(command) || isKeywordCommand(command) || corpusBuiltinMethod(command, dialect)
}

func corpusCommandAllowsStringMultiplication(command string, index int, dialect format.Dialect) bool {
	if command == "CALL" || command == "PRINTVN" || command == "PRINTSN" || isPrintVCommand(command) {
		return true
	}
	switch corpusCommandFieldType(command, index, dialect) {
	case corpusValueString:
		return true
	case corpusValueNumeric:
		return false
	}
	switch command {
	case "RETURNF", "PRINTS", "PRINTSL", "PRINTSW", "PRINTSK", "PRINTSKL", "PRINTSKW", "PRINTSD", "PRINTSDL", "PRINTSDW", "PRINTSINGLES", "PRINTSINGLEVK", "PRINTSINGLEVD", "PRINTSINGLESK", "PRINTSINGLESD", "PRINTFORMS", "PRINTFORMSL", "PRINTFORMSW", "PRINTFORMSK", "PRINTFORMSKL", "PRINTFORMSKW", "PRINTFORMSD", "PRINTFORMSDL", "PRINTFORMSDW", "PRINTSINGLEFORMS", "PRINTSINGLEFORMSK", "PRINTSINGLEFORMSD":
		return index == 0
	case "SAVETEXT":
		return index == 0 || dialect == format.EMEE && index == 1
	case "LOADTEXT":
		return dialect == format.EMEE && index == 0
	case "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC":
		return index <= 1
	case "DT_CELL_SET":
		return index == 0 || index == 2 || index == 3
	case "SETVAR":
		return index <= 1
	case "VARSETEX":
		return index < 2
	case "DT_COLUMN_ADD":
		return index < 3
	case "SUBSTRING", "SUBSTRINGU":
		return index == 0
	case "STRFIND", "STRFINDU":
		return index < 2
	case "REPLACE":
		return index < 3
	case "RETURN", "IF", "ELSEIF", "SIF", "WHILE", "REPEAT", "LOOP", "SELECTCASE", "CASE", "POWER", "GETBIT", "SETBIT", "CLEARBIT", "INVERTBIT", "TIMES", "FOR":
		return false
	default:
		return true
	}
}

func corpusExpressionNeedsExact(src []byte, dialect format.Dialect, expectedNumeric, allowStringMultiplication, expectedString bool) bool {
	src = trimCorpusSpace(src)
	if len(src) == 0 {
		return true
	}
	if src[0] == 0 && !corpusNulEmbeddedInIdentifier(src, 0) {
		return false
	}
	if corpusPostfixGapWithDeferredOperand(src, dialect) {
		return false
	}
	if corpusNulBoundaryExpressionSafe(src, dialect) {
		return false
	}
	if printVHasNumericIdentifierBoundary(src) && !printVNumericLiteralNeedsExact(src) {
		return false
	}
	if corpusIncrementExpressionNeedsExact(src, dialect) {
		return true
	}
	if corpusPrefixIncrementExpressionValid(src, dialect) {
		return false
	}
	deferred := corpusExpressionHasDeferredOperand(src, dialect)
	malformedCall := corpusExpressionHasMalformedCall(src, dialect, allowStringMultiplication)
	if printVNumericLiteralNeedsExact(src) {
		return true
	}
	if corpusExpressionLexicallyIncomplete(src) {
		return true
	}
	if corpusExpressionHasAssignmentOperator(src) && !deferred || malformedCall && !corpusMalformedCallHasDeferredOperand(src, dialect) || corpusExpressionHasKnownStringIndex(src, dialect) && (expectedNumeric || !corpusStandaloneStringIndex(src, dialect)) && !corpusComparisonExpressionValid(src, dialect) && !(corpusIndexedStringCallExpressionSafe(src, dialect) || allowStringMultiplication && (corpusPercentStringMultiplicationExpression(src, dialect) || corpusStringConcatenationExpression(src, dialect))) && !deferred {
		return true
	}
	if corpusOpaqueUnknownMacroShapeDialect(src, dialect) {
		return false
	}
	if expectedNumeric && graphicsStringFieldMode(src, dialect) {
		return true
	}
	if expectedString && corpusExpressionContainsComparisonOperator(src) && corpusComparisonExpressionValid(src, dialect) && corpusComparisonExpressionHasKnownOperands(src, dialect) {
		return true
	}
	if !deferred && corpusKnownMixedExpressionNeedsExact(src, dialect) && !corpusComparisonExpressionValid(src, dialect) && !(corpusIndexedStringCallExpressionSafe(src, dialect) || allowStringMultiplication && (corpusPercentStringMultiplicationExpression(src, dialect) || corpusStringConcatenationExpression(src, dialect))) {
		return true
	}
	if !graphicsNumericExpressionValid(src, true) {
		return !deferred
	}
	if !deferred && corpusMixedQuotedNumericExpressionNeedsExact(src, dialect) {
		return true
	}
	value := corpusProvenValueType(src, dialect)
	return value == corpusValueInvalid && !deferred && !(allowStringMultiplication && corpusPercentStringMultiplicationExpression(src, dialect)) || expectedNumeric && value == corpusValueString
}

func corpusIndexedStringCallExpressionSafe(src []byte, dialect format.Dialect) bool {
	src = corpusStripOuterParens(trimCorpusSpace(src))
	if len(src) == 0 || printVNumericLiteralNeedsExact(src) || !corpusExpressionHasKnownStringIndex(src, dialect) || !corpusExpressionHasNamedCall(src) {
		return false
	}
	if bytes.IndexByte(src, 0) >= 0 || bytes.Contains(src, []byte("[[")) || bytes.Contains(src, []byte("@")) || bytes.Contains(src, []byte("'")) || mandatoryMarkerIndex(src) >= 0 || corpusExpressionHasAssignmentOperator(src) || corpusExpressionLexicallyIncomplete(src) {
		return false
	}
	if !graphicsNumericExpressionValid(src, true) || corpusExpressionHasAdjacentOperands(src, dialect) || corpusExpressionHasMalformedCall(src, dialect, true) {
		return false
	}
	if !bytes.Equal(tokenFingerprintDialect(src, dialect), expressionFingerprintDialect(src, dialect)) {
		return false
	}

	for i := 0; i < len(src); i++ {
		if src[i] != '(' || i == 0 || !isFingerprintWord(src[i-1]) {
			continue
		}
		end := matchingCallDelimiter(src, i, '(', ')')
		if end < 0 {
			return false
		}
		args := src[i+1 : end]
		fields := splitFingerprintFields(args, topLevelCommas(args))
		if len(fields) == 0 {
			return false
		}
		indexed, allNumeric := false, true
		for _, field := range fields {
			field = trimCorpusSpace(field)
			if len(field) == 0 || corpusExpressionLexicallyIncomplete(field) || corpusExpressionHasAssignmentOperator(field) || mandatoryMarkerIndex(field) >= 0 || bytes.IndexByte(field, 0) >= 0 || bytes.Contains(field, []byte("[[")) {
				return false
			}
			if corpusExpressionHasNamedCall(field) {
				return false
			}
			if corpusExpressionHasKnownStringIndex(field, dialect) {
				indexed = true
			}
			if !graphicsNumericExpressionValid(field, false) {
				allNumeric = false
			}
		}
		if indexed || len(fields) >= 3 && allNumeric {
			return true
		}
		i = end
	}
	return false
}

func corpusExpressionHasNamedCall(src []byte) bool {
	for i := 0; i < len(src); {
		switch {
		case src[i] == '\'' || src[i] == '"':
			i = printVQuotedEnd(src, i)
		case src[i] == '@' && i+1 < len(src) && src[i+1] == '"':
			i = quotedFormEnd(src, i)
		case src[i] == '\\' && i+1 < len(src) && src[i+1] == '@':
			if _, _, end, ok := formConditional(src, i); ok {
				i = end + 2
			} else {
				i += 2
			}
		case src[i] == '(' && i > 0 && isFingerprintWord(src[i-1]):
			return true
		default:
			i++
		}
	}
	return false
}

func corpusExpressionHasNestedNamedCall(src []byte) bool {
	for i := 0; i < len(src); {
		if src[i] != '(' || i == 0 || !isFingerprintWord(src[i-1]) {
			i++
			continue
		}
		end := matchingCallDelimiter(src, i, '(', ')')
		if end < 0 {
			return false
		}
		if corpusExpressionHasNamedCall(src[i+1 : end]) {
			return true
		}
		i = end + 1
	}
	return false
}

func corpusExpressionHasNumericIdentifierGlue(src []byte) bool {
	for i := 0; i < len(src); {
		switch {
		case src[i] == '\'' || src[i] == '"':
			i = printVQuotedEnd(src, i)
		case src[i] == '@' && i+1 < len(src) && src[i+1] == '"':
			i = quotedFormEnd(src, i)
		case src[i] == '\\' && i+1 < len(src) && src[i+1] == '@':
			if _, _, end, ok := formConditional(src, i); ok {
				i = end + 2
			} else {
				i += 2
			}
		case src[i] >= '0' && src[i] <= '9' && (i == 0 || !isLHSIdentifierByte(src[i-1])):
			end, ok := printVRuntimeNumberEnd(src, i)
			if !ok || end < len(src) && isLHSIdentifierStart(src[end]) {
				return true
			}
			i = end
		default:
			i++
		}
	}
	return false
}

func corpusNulBoundaryExpressionSafe(src []byte, dialect format.Dialect) bool {
	nul := bytes.IndexByte(src, 0)
	if nul < 0 || corpusNulEmbeddedInIdentifier(src, nul) {
		return false
	}
	prefix := trimCorpusSpace(src[:nul])
	if len(prefix) == 0 || corpusExpressionHasAssignmentOperator(prefix) || !graphicsNumericExpressionValid(prefix, dialect == format.EMEE) {
		return false
	}
	return true
}

func corpusPostfixGapWithDeferredOperand(src []byte, dialect format.Dialect) bool {
	for i := 0; i+2 < len(src); i++ {
		if (src[i] != '+' && src[i] != '-') || src[i+1] != src[i] {
			continue
		}
		j := i + 2
		for j < len(src) && corpusHalfSpace(src[j]) {
			j++
		}
		if j >= len(src) || !(isLHSIdentifierStart(src[j]) || src[j] >= '0' && src[j] <= '9') {
			continue
		}
		if corpusExpressionHasDeferredOperand(src[:i+2], dialect) {
			return true
		}
	}
	return false
}

func corpusExpressionLexicallyIncomplete(src []byte) bool {
	delimiters := make([]byte, 0, 4)
	for i := 0; i < len(src); {
		switch src[i] {
		case 0:
			if !corpusNulEmbeddedInIdentifier(src, i) {
				return len(delimiters) != 0
			}
			i++
		case '"':
			end, complete := printVQuotedEndComplete(src, i)
			if !complete || end <= i || end > len(src) {
				return true
			}
			i = end
		case '\'':
			i = printVAtomEnd(src, i)
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				end, complete := quotedFormEndComplete(src, i)
				if !complete || end <= i || end > len(src) {
					return true
				}
				i = end
			} else {
				i++
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				_, _, end, ok := formConditional(src, i)
				if !ok {
					return true
				}
				i = end + 2
			} else if i+1 < len(src) {
				i += 2
			} else {
				i++
			}
		case '(', '[', '{':
			close := byte(')')
			if src[i] == '[' {
				close = ']'
			} else if src[i] == '{' {
				close = '}'
			}
			delimiters = append(delimiters, close)
			i++
		case ')', ']', '}':
			if len(delimiters) == 0 || delimiters[len(delimiters)-1] != src[i] {
				return true
			}
			delimiters = delimiters[:len(delimiters)-1]
			i++
		default:
			i++
		}
	}
	return len(delimiters) != 0
}

func corpusExpressionContainsComparisonOperator(src []byte) bool {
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
		case '=', '!', '<', '>':
			return true
		}
	}
	return false
}

func corpusPrefixIncrementExpressionValid(src []byte, dialect format.Dialect) bool {
	src = trimCorpusSpace(src)
	if len(src) < 3 || !(bytes.HasPrefix(src, []byte("++")) || bytes.HasPrefix(src, []byte("--"))) {
		return false
	}
	body := trimCorpusSpace(src[2:])
	if len(body) == 0 {
		return false
	}
	target := body
	for _, operator := range []byte{'<', '>', '='} {
		if parts := corpusTopLevelBinaryParts(body, operator); len(parts) == 2 {
			target = trimCorpusSpace(parts[0])
			break
		}
	}
	return corpusExpressionValueType(target, dialect) != corpusValueString && graphicsNumericExpressionValid(body, dialect == format.EMEE)
}

func corpusExpressionHasMalformedCall(src []byte, dialect format.Dialect, allowStringMultiplication bool) bool {
	if mandatoryMarkerIndex(src) >= 0 {
		return false
	}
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
		case '(':
			end := matchingCallDelimiter(src, i, '(', ')')
			if end < 0 {
				return true
			}
			if corpusCallArgumentsMalformed(src[i+1:end], dialect, allowStringMultiplication) {
				return true
			}
			i = end
		}
	}
	return false
}

func corpusMalformedCallHasDeferredOperand(src []byte, dialect format.Dialect) bool {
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
		case '(':
			end := matchingCallDelimiter(src, i, '(', ')')
			if end < 0 {
				return false
			}
			for _, field := range splitFingerprintFields(src[i+1:end], topLevelCommas(src[i+1:end])) {
				if corpusExpressionHasDeferredOperand(trimCorpusSpace(field), dialect) {
					return true
				}
			}
			i = end
		}
	}
	return false
}

func corpusCallArgumentsMalformed(src []byte, dialect format.Dialect, allowStringMultiplication bool) bool {
	for _, field := range splitFingerprintFields(src, topLevelCommas(src)) {
		field = trimCorpusSpace(field)
		if len(field) == 0 {
			continue
		}
		if corpusFormCallArgumentNeedsExact(field, dialect, allowStringMultiplication) {
			return true
		}
	}
	return false
}

func corpusFormCallArgumentsNeedExact(src []byte, dialect format.Dialect, allowFullwidth bool) bool {
	if nul := corpusExpressionNulBoundaryMode(src, false, allowFullwidth); nul >= 0 {
		src = src[:nul]
	}
	if comment := corpusCommandCommentStart(src); comment >= 0 && comment < len(src) {
		src = src[:comment]
	}
	if allowFullwidth {
		src = normalizeFullwidthExpressionSpacesDialect(src, dialect)
	}
	return corpusCallArgumentsMalformed(src, dialect, true)
}

func corpusFormCallArgumentNeedsExact(src []byte, dialect format.Dialect, allowStringMultiplication bool) bool {
	if corpusNumericIdentifierBoundarySafe(src) && !corpusExpressionHasKnownStringIndex(src, dialect) {
		return false
	}
	if corpusExpressionHasAssignmentOperator(src) || corpusExpressionEndsWithOperator(src) || corpusExpressionHasAdjacentOperands(src, dialect) || corpusIncrementExpressionNeedsExact(src, dialect) {
		return true
	}
	return corpusKnownMixedExpressionNeedsExact(src, dialect) && !(allowStringMultiplication && (corpusPercentStringMultiplicationExpression(src, dialect) || corpusStringConcatenationExpression(src, dialect)))
}
