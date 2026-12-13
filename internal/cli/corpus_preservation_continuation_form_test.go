package cli

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/prepaser/erafmt/internal/format"
)

func continuationFormCallBoundaryFingerprint(rows []checkedLine, separator string, dialect format.Dialect, allowFullwidth bool) ([]byte, bool) {
	logical := continuationLogicalSource(rows, separator)
	head := trimGrammarSpace(logical, allowFullwidth)
	_, end := firstWord(head)
	tail := head[end:]
	start := len(tail) - len(trimGrammarSpace(tail, allowFullwidth))
	delimiter := formCallDelimiter(tail, start)
	if delimiter < 0 || tail[delimiter] == ';' {
		return nil, false
	}
	argsStart := len(logical) - len(tail) + delimiter
	out := []byte{'K'}
	state := continuationFormState{}
	offset, commandRow := 0, true
	for i, row := range rows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		split := argsStart - offset - (len(row.body) - len(head))
		split = max(0, min(split, len(head)))
		prefix := head[:split]
		if commandRow && len(prefix) != 0 {
			word, end := firstWord(prefix)
			prefix = append(append([]byte(nil), word...), normalizeFullwidthCommandGap(prefix[end:])...)
			commandRow = false
		}
		var normalized []byte
		normalized, state = normalizeContinuationFormTextState(prefix, allowFullwidth, state)
		out = appendPreservedField(out, normalized)
		if split < len(head) || offset >= argsStart {
			state.code = true
			normalized, state = normalizeContinuationFormTextState(head[split:], allowFullwidth, state)
			out = appendPreservedField(out, tokenFingerprintDialect(normalized, dialect))
		} else {
			out = appendPreservedField(out, nil)
		}
		if i+1 < len(rows) {
			_, state = normalizeContinuationFormTextState([]byte(separator), allowFullwidth, state)
		}
		offset += len(row.body) + len(separator)
	}
	return out, true
}

func continuationFormBoundaryFingerprint(rows []checkedLine, separator, kind string, dialect format.Dialect, allowFullwidth bool) []byte {
	if kind == "graphics" {
		return continuationGraphicsBoundaryFingerprint(rows, separator, dialect, allowFullwidth)
	}
	if kind == "print-v" {
		return continuationPrintVBoundaryFingerprint(rows, separator, dialect, allowFullwidth)
	}
	commandRow := -1
	for i, row := range rows {
		if len(trimGrammarSpace(row.body, allowFullwidth)) != 0 {
			commandRow = i
			break
		}
	}
	out := []byte{'B'}
	formState := continuationFormState{}
	for i, row := range rows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		if i == commandRow {
			word, end := firstWord(head)
			if end > 0 {
				tail := normalizeFullwidthCommandGap(head[end:])
				if kind == "printforms-literal" || kind == "strform-literal" {
					tail = normalizeTrustedCommandGapWithArity(tail, true, false, false)
				}
				if allowFullwidth {
					tail = normalizeFullwidthCommandTailForBoundary(string(word), tail, dialect)
				}
				head = append(append([]byte(nil), word...), tail...)
			}
		}
		var normalized []byte
		normalized, formState = normalizeContinuationFormTextState(head, allowFullwidth, formState)
		out = appendPreservedField(out, normalized)
		if i+1 < len(rows) {
			_, formState = normalizeContinuationFormTextState([]byte(separator), allowFullwidth, formState)
		}
	}
	return out
}

func continuationPrintVBoundaryFingerprint(rows []checkedLine, separator string, dialect format.Dialect, allowFullwidth bool) []byte {
	logical := continuationLogicalSource(rows, separator)
	head := trimGrammarSpace(logical, allowFullwidth)
	word, end := firstWord(head)
	if end == 0 {
		return continuationFormBoundaryFingerprint(rows, separator, "form", dialect, allowFullwidth)
	}
	tail := normalizeFullwidthCommandGap(head[end:])
	if allowFullwidth {
		tail = normalizeFullwidthPrintVTail(tail)
	}
	semantic := joinFingerprint(word, printVFingerprintDialect(tail, allowFullwidth, dialect))
	out := []byte{'V'}
	out = appendPreservedField(out, semantic)
	state := continuationFormState{code: true}
	for i, row := range rows {
		var literals, code []byte
		state = scanContinuationLiterals(row.body, allowFullwidth, state, &literals, &code)
		out = appendPreservedField(out, literals)
		out = appendPreservedField(out, code)
		if i+1 < len(rows) {
			state = scanContinuationLiterals([]byte(separator), allowFullwidth, state, nil, nil)
		}
	}
	return out
}

func continuationGraphicsBoundaryFingerprint(rows []checkedLine, separator string, dialect format.Dialect, allowFullwidth bool) []byte {
	logical := continuationLogicalSource(rows, separator)
	head := trimGrammarSpace(logical, allowFullwidth)
	word, end := firstWord(head)
	if end == 0 {
		return continuationFormBoundaryFingerprint(rows, separator, "form", dialect, allowFullwidth)
	}
	semantic := graphicsFingerprintMode(strings.ToUpper(string(word)), head[end:], dialect, allowFullwidth)
	if fingerprint, ok := continuationGraphicsVirtualSuffixFingerprint(logical, separator, dialect, allowFullwidth); ok {
		semantic = fingerprint
	}
	out := []byte{'G'}
	out = appendPreservedField(out, semantic)
	state := continuationFormState{code: true}
	for i, row := range rows {
		var literals, code []byte
		state = scanContinuationLiterals(row.body, allowFullwidth, state, &literals, &code)
		out = appendPreservedField(out, literals)
		out = appendPreservedField(out, code)
		if i+1 < len(rows) {
			state = scanContinuationLiterals([]byte(separator), allowFullwidth, state, nil, nil)
		}
	}
	return out
}

func continuationGraphicsVirtualSuffixFingerprint(logical []byte, separator string, dialect format.Dialect, allowFullwidth bool) ([]byte, bool) {
	if separator == "" || !bytes.HasSuffix(logical, []byte(separator)) {
		return nil, false
	}
	for _, r := range separator {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r <= unicode.MaxASCII && !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_') {
			return nil, false
		}
	}
	head := trimGrammarSpace(logical, allowFullwidth)
	word, end := firstWord(head)
	command := strings.ToUpper(string(word))
	if command != "PRINT_SPACE" && command != "PRINT_RECT" || end > len(head)-len(separator) {
		return nil, false
	}
	tail := head[end:]
	if corpusStatementNulBoundary(command, tail, dialect, allowFullwidth) >= 0 {
		return nil, false
	}
	full := graphicsFingerprintMode(command, tail, dialect, allowFullwidth)
	if len(full) == 0 || full[0] != 'R' {
		return nil, false
	}
	physical := tail[:len(tail)-len(separator)]
	if allowFullwidth {
		physical = normalizeFullwidthExpressionSpacesDialect(physical, dialect)
		head = normalizeFullwidthExpressionSpacesDialect(head, dialect)
		tail = head[end:]
	}
	fullParts := splitFingerprintFields(tail, topLevelCommas(tail))
	if !graphicsNumericUnknownMode(fullParts[len(fullParts)-1], dialect) {
		return nil, false
	}
	parts := splitFingerprintFields(physical, topLevelCommas(physical))
	if len(parts) != 1 && (command != "PRINT_RECT" || len(parts) != 4) {
		return nil, false
	}
	// The virtual suffix can turn a unit into an unresolved identifier.
	if !graphicsNumericFieldsMode(parts, dialect == format.EMEE || command == "PRINT_SPACE", dialect) {
		if !allowFullwidth || !graphicsDeferredShape(command, fullParts, dialect) {
			return nil, false
		}
		// Deferred shapes permit width normalization, not arbitrary spacing edits.
		return appendPreservedField(appendPreservedField([]byte{'R'}, head), []byte(separator)), true
	}
	out := appendPreservedField([]byte{'G'}, joinFingerprint(word, expressionFingerprintDialect(physical, dialect)))
	out = appendPreservedField(out, tokenFingerprintDialect(head, dialect))
	return appendPreservedField(out, []byte(separator)), true
}

func scanContinuationLiterals(src []byte, allowFullwidth bool, state continuationFormState, literals, code *[]byte) continuationFormState {
	// Terminating NUL tails are split by continuationBoundaryFingerprint.
	emitLiteral := func(data []byte) {
		if literals != nil {
			*literals = append(*literals, data...)
		}
	}
	emitCode := func(data []byte) {
		if code == nil {
			return
		}
		for _, b := range data {
			*code = appendPreservedField(*code, []byte{b})
		}
	}
	for i := 0; i < len(src); {
		inside := state.delimiter != 0
		inFormText := !inside && len(state.frames) != 0
		if state.quote != 0 {
			if src[i] == '\\' && i+1 < len(src) {
				emitLiteral(src[i : i+2])
				i += 2
				continue
			}
			emitLiteral(src[i : i+1])
			if src[i] == state.quote {
				emitCode(src[i : i+1])
				state.quote = 0
			}
			i++
			continue
		}
		if !inside && src[i] == '\\' && i+1 < len(src) {
			if src[i+1] == '@' {
				opening := !state.conditional
				state.conditional = opening
				if opening {
					state.delimiter, state.depth = '?', 0
				}
				emitLiteral(src[i : i+2])
				emitCode(src[i : i+2])
				i += 2
				continue
			}
			if inFormText {
				emitLiteral(src[i : i+2])
				i += 2
				continue
			}
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' && (inside || len(state.frames) == 0) {
			state.frames = append(state.frames, state.continuationFormFrame)
			state.continuationFormFrame = continuationFormFrame{}
			emitLiteral(src[i : i+2])
			emitCode(src[i : i+2])
			i += 2
			continue
		}
		if src[i] == '"' && inFormText {
			state.continuationFormFrame = state.frames[len(state.frames)-1]
			state.frames = state.frames[:len(state.frames)-1]
			emitLiteral(src[i : i+1])
			emitCode(src[i : i+1])
			i++
			continue
		}
		if src[i] == '"' && (inside || state.code && len(state.frames) == 0) {
			state.quote = '"'
			emitLiteral(src[i : i+1])
			emitCode(src[i : i+1])
			i++
			continue
		}
		if !inside && !inFormText {
			switch src[i] {
			case ';':
				emitCode(src[i : i+1])
				if corpusProtectedComment(src[i:]) {
					emitLiteral(src[i:])
				}
				return state
			case '\'':
				emitCode(src[i : i+1])
				start := i
				for i < len(src) && src[i] != 0 {
					if src[i] == '\\' && i+1 < len(src) {
						i += 2
						continue
					}
					if src[i] == ',' {
						break
					}
					i++
				}
				emitLiteral(src[start:i])
				continue
			}
		}
		if inside && ((state.delimiter == '{' && src[i] == '}') || (state.delimiter == '%' && src[i] == '%') || (state.delimiter == '?' && state.depth == 0 && src[i] == '?')) {
			emitLiteral(src[i : i+1])
			emitCode(src[i : i+1])
			i++
			state.delimiter = 0
			continue
		}
		if !inside && inFormText && (src[i] == '{' || src[i] == '%') {
			state.delimiter = src[i]
			emitLiteral(src[i : i+1])
			emitCode(src[i : i+1])
			i++
			continue
		}
		if state.delimiter == '?' {
			switch src[i] {
			case '(', '[':
				state.depth++
			case ')', ']':
				if state.depth > 0 {
					state.depth--
				}
			}
		}
		if inside {
			if size := continuationGrammarSpaceSize(src[i:], allowFullwidth); size != 0 {
				i += size
				continue
			}
			emitCode(src[i : i+1])
			i++
			continue
		}
		if inFormText {
			emitLiteral(src[i : i+1])
		} else if size := continuationGrammarSpaceSize(src[i:], allowFullwidth); size == 0 {
			emitCode(src[i : i+1])
		} else {
			i += size
			continue
		}
		i++
	}
	return state
}

func continuationGrammarSpaceSize(src []byte, allowFullwidth bool) int {
	if len(src) == 0 {
		return 0
	}
	if src[0] == ' ' || src[0] == '\t' {
		return 1
	}
	if allowFullwidth && bytes.HasPrefix(src, []byte("\u3000")) {
		return 3
	}
	return 0
}
