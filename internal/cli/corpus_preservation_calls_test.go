package cli

import (
	"bytes"
	"fmt"

	"github.com/prepaser/erafmt/internal/format"
)

func formCallFingerprintDialect(tail []byte, dialect format.Dialect) []byte {
	return callFingerprintModeDialect(tail, false, dialect, true)
}

func formCallFingerprintFullwidthDialect(tail []byte, dialect format.Dialect) []byte {
	return callFingerprintModeDialect(tail, true, dialect, true)
}

func plainCallFingerprintDialect(tail []byte, dialect format.Dialect) []byte {
	return callFingerprintModeDialect(tail, false, dialect, false)
}

func corpusFormCallTailNeedsExact(tail []byte, dialect format.Dialect, allowFullwidth bool) bool {
	tail = commandTail(tail)
	start := 0
	for start < len(tail) {
		if tail[start] == ' ' || tail[start] == '\t' {
			start++
			continue
		}
		if allowFullwidth && bytes.HasPrefix(tail[start:], []byte("\u3000")) {
			start += 3
			continue
		}
		break
	}
	if start >= len(tail) {
		return false
	}
	delimiter := formCallDelimiter(tail, start)
	if delimiter < 0 {
		return false
	}
	if tail[delimiter] == '(' || tail[delimiter] == '[' {
		close := byte(')')
		if tail[delimiter] == '[' {
			close = ']'
		}
		end := matchingCallDelimiter(tail, delimiter, tail[delimiter], close)
		return end < 0 || corpusFormCallArgumentsNeedExact(tail[delimiter+1:end], dialect, allowFullwidth)
	}
	if tail[delimiter] == ',' {
		return corpusFormCallArgumentsNeedExact(tail[delimiter+1:], dialect, allowFullwidth)
	}
	return false
}

func callFingerprintModeDialect(tail []byte, allowFullwidth bool, dialect format.Dialect, formTarget bool) []byte {
	tail = commandTail(tail)
	start := 0
	for start < len(tail) && (tail[start] == ' ' || tail[start] == '\t') {
		start++
	}
	if start == len(tail) {
		return tail
	}
	delimiter := formCallDelimiter(tail, start)
	if !formTarget {
		delimiter = plainCallDelimiter(tail, start)
	}
	nameEnd := len(tail)
	if delimiter >= 0 {
		nameEnd = delimiter
	}
	for nameEnd > start && (tail[nameEnd-1] == ' ' || tail[nameEnd-1] == '\t') {
		if escapedCallTargetByte(tail, nameEnd-1) {
			break
		}
		nameEnd--
	}
	var out bytes.Buffer
	out.WriteString("T")
	target := tail[start:nameEnd]
	if formTarget && allowFullwidth {
		target = normalizeFullwidthFormPayloadDialect(target, dialect)
	}
	if formTarget {
		out.Write(formFingerprintDialect(target, dialect))
	} else {
		fmt.Fprintf(&out, "%d:", len(target))
		out.Write(target)
	}
	out.WriteByte(0)
	if delimiter < 0 {
		return append(out.Bytes(), commentFingerprint(nil)...)
	}
	pos := delimiter
	for pos < len(tail) && (tail[pos] == ' ' || tail[pos] == '\t' || allowFullwidth && bytes.HasPrefix(tail[pos:], []byte("\xE3\x80\x80"))) {
		if allowFullwidth && bytes.HasPrefix(tail[pos:], []byte("\xE3\x80\x80")) {
			pos += 3
			continue
		}
		pos++
	}
	for pos < len(tail) && (tail[pos] == '[' || tail[pos] == '(') {
		open := tail[pos]
		close := byte(')')
		if open == '[' {
			close = ']'
		}
		end := matchingCallDelimiter(tail, pos, open, close)
		if end < 0 {
			if mandatoryMarkerIndex(tail[pos:]) >= 0 {
				return append(out.Bytes(), expressionFingerprintDialect(tail[pos:], dialect)...)
			}
			return append(out.Bytes(), tail[pos:]...)
		}
		out.WriteByte(open)
		args := tail[pos+1 : end]
		if corpusFormCallArgumentsNeedExact(args, dialect, allowFullwidth) {
			out.WriteByte('R')
			fmt.Fprintf(&out, "%d:", len(args))
			out.Write(args)
		} else {
			if allowFullwidth {
				args = normalizeFullwidthExpressionSpacesDialect(args, dialect)
			}
			out.Write(expressionFingerprintDialect(args, dialect))
		}
		out.WriteByte(close)
		pos = end + 1
		for pos < len(tail) && (tail[pos] == ' ' || tail[pos] == '\t' || allowFullwidth && bytes.HasPrefix(tail[pos:], []byte("\xE3\x80\x80"))) {
			if allowFullwidth && bytes.HasPrefix(tail[pos:], []byte("\xE3\x80\x80")) {
				pos += 3
				continue
			}
			pos++
		}
		if pos >= len(tail) || (tail[pos] != '[' && tail[pos] != '(') {
			break
		}
	}
	if pos < len(tail) && tail[pos] == ',' {
		out.WriteByte(',')
		args := tail[pos+1:]
		commentArgs := trimGrammarSpace(args, allowFullwidth)
		if len(commentArgs) != 0 && commentArgs[0] == ';' && !bytes.HasPrefix(commentArgs, []byte(";!;")) {
			out.Write(commentFingerprint(commentArgs))
		} else if corpusFormCallArgumentsNeedExact(args, dialect, allowFullwidth) {
			out.WriteByte('R')
			fmt.Fprintf(&out, "%d:", len(args))
			out.Write(args)
		} else {
			if allowFullwidth {
				args = normalizeFullwidthExpressionSpacesDialect(args, dialect)
			}
			out.Write(expressionFingerprintDialect(args, dialect))
		}
	} else if pos < len(tail) && tail[pos] == ';' {
		out.Write(commentFingerprint(tail[pos:]))
	} else if pos < len(tail) {
		out.Write(tail[pos:])
	}
	return out.Bytes()
}

func escapedCallTargetByte(src []byte, index int) bool {
	backslashes := 0
	for i := index - 1; i >= 0 && src[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 != 0
}

func formCallDelimiter(src []byte, start int) int {
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '\\':
			if i+1 < len(src) {
				i++
			}
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				end := quotedFormEnd(src, i)
				if end > i+2 && end <= len(src) {
					i = end - 1
				}
			}
		case '%', '{':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end
			}
		case '(', '[', ',', ';':
			return i
		}
	}
	return -1
}

func plainCallDelimiter(src []byte, start int) int {
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '\\':
			if i+1 < len(src) {
				i++
			}
		case '(', '[', ',', ';':
			return i
		}
	}
	return -1
}

func matchingCallDelimiter(src []byte, start int, open, close byte) int {
	depth := 0
	for i := start; i < len(src); i++ {
		switch src[i] {
		case '"':
			i = printVQuotedEnd(src, i) - 1
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				end := quotedFormEnd(src, i)
				if end > i+2 && end <= len(src) {
					i = end - 1
				}
			}
		case '\\':
			if i+1 < len(src) {
				i++
			}
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i
			}
		case ';':
			return -1
		}
	}
	return -1
}

func isFormCallCommand(command string) bool {
	switch command {
	case "FUNC", "CALLFORM", "CALLFORMF", "JUMPFORM", "GOTOFORM", "TRYCALLFORM", "TRYCALLFORMF", "TRYJUMPFORM", "TRYGOTOFORM", "TRYCCALLFORM", "TRYCJUMPFORM", "TRYCGOTOFORM":
		return true
	default:
		return false
	}
}

func isPlainCallCommand(command string) bool {
	switch command {
	case "CALL", "CALLF", "JUMP", "GOTO", "TRYCALL", "TRYJUMP", "TRYGOTO", "TRYCALLF", "TRYCCALL", "TRYCJUMP", "TRYCGOTO", "CALLSHARP":
		return true
	default:
		return false
	}
}
