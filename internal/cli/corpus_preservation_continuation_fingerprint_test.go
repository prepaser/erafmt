package cli

import (
	"bytes"
	"encoding/binary"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

const continuationBoundaryMarker byte = 0x1e

func continuationBoundaryMarkerFor(src []byte) (byte, bool) {
	for marker := byte(1); marker < 0x20; marker++ {
		if marker == '\t' || marker == '\v' || marker == '\f' || marker == '\r' || marker == '\n' {
			continue
		}
		if !bytes.Contains(src, []byte{marker}) {
			return marker, true
		}
	}
	return 0, false
}

func continuationFingerprintForKind(src []byte, kind string, dialect format.Dialect, allowFullwidth bool) []byte {
	if kind == "form" {
		if allowFullwidth {
			return formFingerprintDialect(normalizeFullwidthFormPayloadDialect(src, dialect), dialect)
		}
		return formFingerprintDialect(src, dialect)
	}
	if kind == "form-call" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			tail := head[end:]
			if allowFullwidth {
				tail = normalizeFullwidthCommandGap(tail)
				return joinFingerprint(word, formCallFingerprintFullwidthDialect(tail, dialect))
			}
			return joinFingerprint(word, formCallFingerprintDialect(tail, dialect))
		}
	}
	if kind == "form-any" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			tail := head[end:]
			if allowFullwidth {
				tail = normalizeFullwidthFormPayloadDialect(trimLeadingGrammarSpace(tail), dialect)
			} else {
				tail = bytes.TrimLeft(tail, " \t")
			}
			return joinFingerprint(word, formFingerprintDialect(tail, dialect))
		}
		return append([]byte(nil), src...)
	}
	if kind == "printforms-literal" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			tail := head[end:]
			if allowFullwidth {
				tail = normalizeFullwidthPrintFormsTailDialect(tail, dialect)
			}
			if fingerprint, ok := printFormsLiteralFingerprintDialect(tail, dialect); ok {
				return joinFingerprint(word, fingerprint)
			}
		}
	}
	if kind == "strform-literal" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			if fingerprint, ok := directSTRFORMLiteralFingerprintDialect(head[end:], allowFullwidth, dialect); ok {
				return joinFingerprint(word, fingerprint)
			}
		}
	}
	if kind == "print-v" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			tail := normalizeFullwidthCommandGap(head[end:])
			if allowFullwidth {
				tail = normalizeFullwidthPrintVTail(tail)
			}
			return joinFingerprint(word, printVFingerprintDialect(tail, allowFullwidth, dialect))
		}
	}
	if kind == "input" {
		head := trimGrammarSpace(src, allowFullwidth)
		word, end := firstWord(head)
		if end > 0 {
			tail := head[end:]
			command := strings.ToUpper(string(word))
			if allowFullwidth {
				tail = normalizeFullwidthCommandGap(tail)
				if isInputCommand(command, dialect) {
					tail = normalizeFullwidthInputTail(command, tail, dialect)
				} else {
					tail = normalizeFullwidthInputExpressionTail(command, tail, dialect)
				}
			}
			if isInputExpressionCommand(command, dialect) {
				return joinFingerprint(word, inputExpressionFingerprint(command, tail, dialect))
			}
			return joinFingerprint(word, inputFingerprint(command, tail, dialect))
		}
	}
	if kind == "comment" {
		return standaloneCommentFingerprint(src)
	}
	if kind == "define" {
		return defineFingerprintWithFullwidth(src, allowFullwidth)
	}
	if kind == "assignment" {
		if _, fingerprint := assignmentPreservationFingerprint(src, dialect, allowFullwidth, nil); fingerprint != nil {
			return fingerprint
		}
	}
	if allowFullwidth {
		src = normalizeFullwidthExpressionSpaces(src)
	}
	return expressionFingerprintDialect(src, dialect)
}

func appendPreservedField(dst, field []byte) []byte {
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(field)))
	dst = append(dst, size[:]...)
	return append(dst, field...)
}

func continuationCommentFingerprint(body []byte) []byte {
	head := bytes.TrimLeft(body, " \t")
	if len(head) == 0 || head[0] != ';' || corpusProtectedComment(head) {
		return append([]byte(nil), body...)
	}
	return standaloneCommentFingerprint(head)
}

func continuationLogicalFingerprint(src []byte, dialect format.Dialect, allowFullwidth bool, declarations *corpusDeclarations) (kind string, fingerprint []byte, exact bool) {
	head := trimGrammarSpace(src, allowFullwidth)
	markers, head := corpusStripMarkers(head, sourcePreservationOptions{dialect: dialect, allowFullwidthSpace: allowFullwidth})
	if markers || bytes.Contains(src, []byte("[[")) || bytes.Contains(src, []byte(";!;")) || bytes.Contains(src, []byte(";#;")) {
		return "protected", append([]byte(nil), src...), true
	}
	if len(head) == 0 {
		return "unknown", append([]byte(nil), src...), true
	}
	if head[0] == ';' {
		if corpusProtectedComment(head) {
			return "protected", append([]byte(nil), src...), true
		}
		return "comment", standaloneCommentFingerprint(head), false
	}
	if head[0] == '@' {
		if allowFullwidth {
			head = normalizeFullwidthExpressionSpaces(head)
		}
		return "function-header", tokenFingerprint(head), false
	}
	if head[0] == '$' {
		if allowFullwidth {
			head = normalizeFullwidthExpressionSpaces(head)
		}
		return "goto-label", tokenFingerprint(head), false
	}
	if head[0] == '[' {
		fingerprint, trusted := corpusPreprocessorFingerprintMode(head, allowFullwidth)
		return "preprocessor", fingerprint, !trusted
	}
	if head[0] == '#' {
		if isDefineDirective(head) {
			return "define", defineFingerprintWithFullwidth(head, allowFullwidth), true
		}
		if !corpusKnownSharpDeclaration(head) {
			if corpusUnknownSharpNeedsExact(head) {
				return "declaration", trimGrammarSpaceRight(head, allowFullwidth), true
			}
			if allowFullwidth {
				head = normalizeFullwidthExpressionSpaces(head)
			}
			return "declaration", tokenFingerprint(head), false
		}
		if allowFullwidth {
			head = normalizeFullwidthExpressionSpaces(head)
		}
		return "declaration", tokenFingerprint(head), false
	}
	route := statementRouteForHead(head, dialect, allowFullwidth, declarations)
	if route.kind == "unknown" || route.end == 0 && route.kind != "assignment" && route.kind != "numeric-assignment" && route.kind != "increment" {
		return "unknown", append([]byte(nil), src...), true
	}
	if route.kind == "print" && isPrintVCommandDialect(route.upper, dialect) {
		return "print-v", route.fingerprint, false
	}
	if route.kind == "form-call" && corpusFormCallTailNeedsExact(head[route.end:], dialect, allowFullwidth) {
		return route.kind, route.fingerprint, true
	}
	return route.kind, route.fingerprint, route.kind == "raw" || route.kind == "data" || route.kind == "print" || route.kind == "void"
}
