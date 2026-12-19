package cli

import (
	"bytes"

	"github.com/prepaser/erafmt/internal/format"
)

func continuationFingerprint(rows []checkedLine, separator string, dialect format.Dialect, allowFullwidth bool, declarations *corpusDeclarations) []byte {
	logical := continuationLogicalSource(rows, separator)
	kind, logicalFingerprint, exact := continuationLogicalFingerprint(logical, dialect, allowFullwidth, declarations)
	fingerprintRows := rows
	if separator == "" && (!exact || kind == "void") {
		fingerprintRows = normalizeEmptyJoinTrailingCode(rows, kind, allowFullwidth)
		normalizedLogical := continuationLogicalSource(fingerprintRows, separator)
		if !bytes.Equal(normalizedLogical, logical) {
			logical = normalizedLogical
			kind, logicalFingerprint, exact = continuationLogicalFingerprint(logical, dialect, allowFullwidth, declarations)
		}
	}
	if kind == "void" && continuationVoidTrivia(logical, allowFullwidth) {
		exact = false
	}
	boundaryMarker := continuationBoundaryMarker
	if bytes.Contains(logical, []byte{boundaryMarker}) {
		if marker, ok := continuationBoundaryMarkerFor(logical); ok {
			boundaryMarker = marker
		} else {
			exact = true
		}
	}
	if kind == "graphics" && !exact {
		if fingerprint, ok := continuationGraphicsVirtualSuffixFingerprint(logical, separator, dialect, allowFullwidth); ok {
			logicalFingerprint = fingerprint
		}
	}
	protectedRows := make([]bool, len(fingerprintRows))
	for i, row := range fingerprintRows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		markers, _ := corpusStripMarkers(head, sourcePreservationOptions{dialect: dialect, allowFullwidthSpace: allowFullwidth})
		if markers || len(head) != 0 && head[0] == ';' && corpusProtectedComment(head) {
			protectedRows[i] = true
		}
	}
	boundaryFingerprint := logicalFingerprint
	if !exact {
		boundaryFingerprint = continuationBoundaryFingerprint(fingerprintRows, separator, kind, boundaryMarker, dialect, allowFullwidth)
	}
	out := appendPreservedField(nil, []byte(kind))
	out = appendPreservedField(out, logicalFingerprint)
	out = appendPreservedField(out, boundaryFingerprint)
	for i, row := range fingerprintRows {
		rowFingerprint := []byte{'i'}
		indent := append([]byte(nil), row.body[:len(row.body)-len(trimGrammarSpace(row.body, allowFullwidth))]...)
		rowFingerprint = appendPreservedField(rowFingerprint, indent)
		if exact || protectedRows[i] || kind == "unknown" {
			rowFingerprint[0] = 'e'
			rowFingerprint = appendPreservedField(rowFingerprint, row.body)
		}
		out = appendPreservedField(out, rowFingerprint)
	}
	return out
}

func continuationLogicalSource(rows []checkedLine, separator string) []byte {
	logical := make([]byte, 0)
	for _, row := range rows {
		logical = append(logical, row.body...)
		logical = append(logical, separator...)
	}
	return logical
}

func normalizeEmptyJoinTrailingCode(rows []checkedLine, kind string, allowFullwidth bool) []checkedLine {
	if kind != "print-v" && kind != "void" && kind != "expression" {
		return rows
	}
	logical := trimGrammarSpace(continuationLogicalSource(rows, ""), allowFullwidth)
	_, commandEnd := firstWord(logical)
	if commandEnd == 0 {
		return rows
	}
	tail := logical[commandEnd:]
	trivia := len(trimGrammarSpaceRight(tail, allowFullwidth)) == 0
	if kind == "print-v" && !trivia {
		trivia = printVTrailingGrammar(tail, allowFullwidth)
	}
	if kind == "void" && !trivia {
		trivia = continuationVoidTrivia(logical, allowFullwidth)
	}
	if !trivia {
		return rows
	}
	last := -1
	for i, row := range rows {
		if len(trimGrammarSpaceBoth(row.body, allowFullwidth)) != 0 {
			last = i
		}
	}
	if last < 0 {
		return rows
	}
	body := rows[last].body
	normalized := trimGrammarSpaceRight(body, allowFullwidth)
	if len(normalized) == len(body) {
		return rows
	}
	copyRows := append([]checkedLine(nil), rows...)
	copyRows[last].body = normalized
	return copyRows
}

func continuationVoidTrivia(src []byte, allowFullwidth bool) bool {
	head := trimGrammarSpace(src, allowFullwidth)
	_, end := firstWord(head)
	if end == 0 {
		return false
	}
	tail := trimGrammarSpace(head[end:], allowFullwidth)
	if len(tail) == 0 {
		return true
	}
	return tail[0] == ';' && mandatoryMarkerSpan(tail, 0) == 0 && !corpusProtectedComment(tail)
}

func trimGrammarSpaceRight(src []byte, allowFullwidth bool) []byte {
	end := len(src)
	for end > 0 {
		switch {
		case src[end-1] == ' ' || src[end-1] == '\t':
			end--
		case allowFullwidth && end >= 3 && bytes.Equal(src[end-3:end], []byte("\u3000")):
			end -= 3
		default:
			return src[:end]
		}
	}
	return src[:end]
}

func continuationBoundaryFingerprint(rows []checkedLine, separator, kind string, marker byte, dialect format.Dialect, allowFullwidth bool) []byte {
	logical := continuationLogicalSource(rows, separator)
	if fingerprint, ok := continuationBoundaryContextFingerprint(rows, separator, kind, logical, dialect, allowFullwidth); ok {
		return fingerprint
	}
	if boundary := continuationNulBoundary(logical, kind, dialect, allowFullwidth); boundary >= 0 {
		return continuationBoundaryFingerprintNul(rows, separator, kind, marker, dialect, allowFullwidth, boundary)
	}
	if kind == "graphics" {
		if _, ok := continuationGraphicsVirtualSuffixFingerprint(logical, separator, dialect, allowFullwidth); ok {
			return continuationGraphicsBoundaryFingerprint(rows, separator, dialect, allowFullwidth)
		}
	}
	if fingerprint, ok := continuationArgumentBoundaryFingerprint(rows, separator, kind, dialect, allowFullwidth); ok {
		return fingerprint
	}
	if continuationKindHasForm(kind) && continuationRowsHaveNormalForm(rows, separator, dialect) {
		if kind == "form-call" {
			if fingerprint, ok := continuationFormCallBoundaryFingerprint(rows, separator, dialect, allowFullwidth); ok {
				return fingerprint
			}
		}
		return continuationFormBoundaryFingerprint(rows, separator, kind, dialect, allowFullwidth)
	}
	if kind == "input" {
		return continuationInputBoundaryFingerprint(rows, dialect, allowFullwidth)
	}
	commandRow := -1
	if allowFullwidth {
		for i, row := range rows {
			if len(trimGrammarSpace(row.body, true)) != 0 {
				commandRow = i
				break
			}
		}
	}
	out := make([]byte, 0)
	for i, row := range rows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		if allowFullwidth && i == commandRow {
			head = normalizeFullwidthContinuationCommand(head, kind, dialect)
			if kind == "void" {
				head = normalizeFullwidthVoidCommand(head)
			}
		}
		if kind == "form" || kind == "form-any" {
			head = normalizeFormContinuationRow(head, allowFullwidth)
		} else if allowFullwidth && i != commandRow {
			head = normalizeFullwidthContinuationRow(head, kind, dialect)
		}
		if (kind == "comment" || kind == "void") && len(head) != 0 && head[0] == ';' {
			out = append(out, continuationCommentFingerprint(head)...)
		} else if (kind == "expression" || kind == "print-v") && continuationRowHasNumericIdentifierBoundary(head, rows, i, separator) && !printVNumericLiteralNeedsExact(head) {
			out = append(out, tokenFingerprintDialect(head, dialect)...)
		} else {
			out = append(out, head...)
		}
		out = append(out, separator...)
		if i+1 < len(rows) {
			out = append(out, marker)
		}
	}
	leading := 0
	for leading < len(out) && out[leading] == marker {
		leading++
	}
	if leading == 0 {
		return continuationFingerprintForKind(out, kind, dialect, allowFullwidth)
	}
	canonical := continuationFingerprintForKind(out[leading:], kind, dialect, allowFullwidth)
	return append(bytes.Repeat([]byte{marker}, leading), canonical...)
}
