package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func continuationBoundaryContextFingerprint(rows []checkedLine, separator, kind string, logical []byte, dialect format.Dialect, allowFullwidth bool) ([]byte, bool) {
	logicalKind, _, exact := continuationLogicalFingerprint(logical, dialect, allowFullwidth, nil)
	if exact {
		return nil, false
	}
	if logicalKind != kind {
		return nil, false
	}
	first := -1
	for i, row := range rows {
		if len(trimGrammarSpace(row.body, allowFullwidth)) != 0 {
			first = i
			break
		}
	}
	if first < 0 {
		return nil, false
	}
	head := trimGrammarSpace(rows[first].body, allowFullwidth)
	word, end := firstWord(head)
	if end == 0 {
		return nil, false
	}
	command := strings.ToUpper(string(word))
	commandGap := func(row []byte) bool {
		head := trimGrammarSpace(row, allowFullwidth)
		_, end := firstWord(head)
		return end != 0 && len(trimGrammarSpace(head[end:], allowFullwidth)) == 0
	}
	switch kind {
	case "print-v":
		if first == 0 || command != "PRINTV" {
			return nil, false
		}
		next := trimGrammarSpace(rows[first].body, allowFullwidth)
		_, end = firstWord(next)
		if end == 0 {
			return nil, false
		}
		next = trimGrammarSpace(next[end:], allowFullwidth)
		if len(next) == 0 || next[0] != '\'' {
			return nil, false
		}
		return continuationContextRowsFingerprint(rows, allowFullwidth, 'P', func(i int, head []byte) []byte {
			if i < first || len(head) == 0 {
				return nil
			}
			if i == first {
				return continuationFingerprintForKind(head, kind, dialect, allowFullwidth)
			}
			return tokenFingerprintDialect(head, dialect)
		}), true
	case "expression":
		if command == "TRYCALL" && separator == "\"" && first+1 < len(rows) && bytes.IndexByte(logical, 0) >= 0 {
			return continuationContextRowsFingerprint(rows, allowFullwidth, 'C', func(_ int, head []byte) []byte {
				if len(head) == 0 {
					return nil
				}
				return tokenFingerprintDialect(head, dialect)
			}), true
		}
		if command == "PRINTFORMS" && separator == "@" && first+1 < len(rows) && bytes.IndexByte(logical, 0) >= 0 && commandGap(rows[first].body) {
			next := trimGrammarSpace(rows[first+1].body, allowFullwidth)
			if len(next) != 0 && next[0] == '"' {
				return continuationContextRowsFingerprint(rows, allowFullwidth, 'F', func(i int, head []byte) []byte {
					if i == first+1 {
						head = append([]byte{'@'}, head...)
						return expressionFingerprintDialect(head, dialect)
					}
					if len(head) == 0 {
						return nil
					}
					return tokenFingerprintDialect(head, dialect)
				}), true
			}
		}
	case "form-call":
		if bytes.IndexByte(logical, 0) >= 0 && command == "CALLFORM" {
			for _, row := range rows {
				if head := trimGrammarSpace(row.body, allowFullwidth); len(head) != 0 && head[0] == 0 {
					return continuationFormCallContextBoundaryFingerprint(rows, first, dialect, allowFullwidth), true
				}
			}
			if fingerprint, ok := continuationFormCallBoundaryFingerprint(rows, separator, dialect, allowFullwidth); ok {
				return fingerprint, true
			}
			return continuationFormCallContextBoundaryFingerprint(rows, first, dialect, allowFullwidth), true
		}
	case "form":
		if separator == "" && first+1 < len(rows) {
			body := rows[first].body
			if len(body) != 0 && body[len(body)-1] == '\\' && (len(body) < 2 || body[len(body)-2] != '\\') {
				next := trimGrammarSpace(rows[first+1].body, allowFullwidth)
				if len(next) != 0 && next[0] == '@' {
					return continuationFormContextBoundaryFingerprint(rows, separator, dialect, allowFullwidth), true
				}
			}
		}
	}
	return nil, false
}

func continuationContextRowsFingerprint(rows []checkedLine, allowFullwidth bool, prefix byte, fingerprint func(int, []byte) []byte) []byte {
	out := []byte{prefix}
	opaque := false
	for i, row := range rows {
		if opaque {
			out = appendPreservedField(out, row.body)
			continue
		}
		head := trimGrammarSpace(row.body, allowFullwidth)
		out = appendPreservedField(out, fingerprint(i, head))
		opaque = bytes.IndexByte(head, 0) >= 0
	}
	return out
}

func continuationFormCallContextBoundaryFingerprint(rows []checkedLine, commandRow int, dialect format.Dialect, allowFullwidth bool) []byte {
	return continuationContextRowsFingerprint(rows, allowFullwidth, 'K', func(i int, head []byte) []byte {
		if len(head) == 0 {
			return nil
		}
		if i == commandRow {
			word, end := firstWord(head)
			tail := head[end:]
			if allowFullwidth {
				tail = normalizeFullwidthCommandGap(tail)
				return joinFingerprint(word, formCallFingerprintFullwidthDialect(tail, dialect))
			}
			return joinFingerprint(word, formCallFingerprintDialect(tail, dialect))
		}
		return tokenFingerprintDialect(head, dialect)
	})
}

func continuationFormContextBoundaryFingerprint(rows []checkedLine, separator string, dialect format.Dialect, allowFullwidth bool) []byte {
	out := []byte{'B'}
	state := continuationFormState{}
	opaque := false
	pendingEscape := false
	for i, row := range rows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		if opaque {
			out = appendPreservedField(out, row.body)
			continue
		}
		code := head
		var suffix []byte
		if boundary := corpusFormNulBoundaryMode(head, allowFullwidth); boundary >= 0 {
			code, suffix = head[:boundary], head[boundary:]
		}
		input := code
		if pendingEscape && separator == "" {
			input = append([]byte{'\\'}, code...)
		}
		normalized, next := normalizeContinuationFormTextState(input, allowFullwidth, state)
		if pendingEscape && separator == "" && len(normalized) != 0 && normalized[0] == '\\' {
			normalized = normalized[1:]
		}
		if suffix != nil {
			normalized = append(normalized, suffix...)
			opaque = true
		}
		out = appendPreservedField(out, normalized)
		state = next
		pendingEscape = separator == "" && continuationTrailingEscape(code)
		if i+1 < len(rows) && !opaque && separator != "" {
			_, state = normalizeContinuationFormTextState([]byte(separator), allowFullwidth, state)
		}
	}
	return out
}

func continuationTrailingEscape(src []byte) bool {
	backslashes := 0
	for i := len(src) - 1; i >= 0 && src[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 != 0
}

func continuationNulBoundary(src []byte, kind string, dialect format.Dialect, allowFullwidth bool) int {
	head := trimGrammarSpace(src, allowFullwidth)
	word, end := firstWord(head)
	if end == 0 {
		switch kind {
		case "assignment", "numeric-assignment", "expression", "increment", "print-v":
			if boundary := corpusExpressionNulBoundaryMode(head, kind == "print-v", allowFullwidth); boundary >= 0 {
				return len(src) - len(head) + boundary
			}
		}
		return -1
	}
	tail := head[end:]
	boundary := -1
	if kind == "form" {
		boundary = corpusFormNulBoundaryMode(tail, allowFullwidth)
	} else {
		boundary = corpusStatementNulBoundary(strings.ToUpper(string(word)), tail, dialect, allowFullwidth)
	}
	if boundary < 0 {
		return -1
	}
	return len(src) - len(head) + end + boundary
}

func continuationBoundaryFingerprintNul(rows []checkedLine, separator, kind string, marker byte, dialect format.Dialect, allowFullwidth bool, boundary int) []byte {
	prefixRows := make([]checkedLine, len(rows))
	position := 0
	found := false
	for i, row := range rows {
		prefixRows[i] = row
		if found {
			prefixRows[i].body = nil
		} else if boundary < position+len(row.body) {
			prefixRows[i].body = row.body[:boundary-position]
			found = true
		}
		position += len(row.body) + len(separator)
	}
	if !found {
		return continuationBoundaryFingerprint(rows, separator, kind, marker, dialect, allowFullwidth)
	}
	out := continuationBoundaryFingerprint(prefixRows, separator, kind, marker, dialect, allowFullwidth)
	out = appendPreservedField(out, []byte{'N'})
	position = 0
	found = false
	for _, row := range rows {
		var suffix []byte
		if found {
			suffix = row.body
		} else if boundary < position+len(row.body) {
			suffix = row.body[boundary-position:]
			found = true
		}
		out = appendPreservedField(out, suffix)
		position += len(row.body) + len(separator)
	}
	return out
}

func continuationRowHasNumericIdentifierBoundary(head []byte, rows []checkedLine, index int, separator string) bool {
	if len(head) == 0 {
		return false
	}
	if printVHasNumericIdentifierBoundary(head) {
		return true
	}
	if continuationRowHasProtectedPayload(head) {
		return false
	}
	nextBodyLen := 0
	if index+1 < len(rows) {
		nextBodyLen = len(rows[index+1].body)
	}
	probe := make([]byte, 0, len(head)+len(separator)+nextBodyLen)
	probe = append(probe, head...)
	probe = append(probe, separator...)
	if index+1 < len(rows) {
		probe = append(probe, rows[index+1].body...)
	}
	return printVNumericIdentifierBoundary(probe, len(head))
}

func continuationRowHasProtectedPayload(head []byte) bool {
	return bytes.HasPrefix(head, []byte(";^;")) || bytes.Contains(head, []byte("[[")) || bytes.Contains(head, []byte(";!;")) || bytes.Contains(head, []byte(";#;")) || bytes.IndexByte(head, 0) >= 0 || incrementCommentStart(head) < len(head) || strings.ContainsAny(string(head), "'\"`")
}

func continuationKindHasForm(kind string) bool {
	switch kind {
	case "form", "form-any", "form-call", "printforms-literal", "strform-literal", "print-v", "graphics":
		return true
	default:
		return false
	}
}

func continuationRowsHaveNormalForm(rows []checkedLine, separator string, dialect format.Dialect) bool {
	logical := continuationLogicalSource(rows, separator)
	fingerprint := formFingerprintDialect(logical, dialect)
	hasForm := bytes.Contains(fingerprint, []byte("P{")) || bytes.Contains(fingerprint, []byte("P%"))
	return hasForm && !bytes.Contains(fingerprint, []byte("P{R")) && !bytes.Contains(fingerprint, []byte("P%R"))
}
