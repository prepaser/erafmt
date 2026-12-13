package cli

import (
	"bytes"
	"fmt"

	"github.com/prepaser/erafmt/internal/format"
)

func tokenFingerprint(src []byte) []byte {
	return tokenFingerprintDialect(src, format.CommonDialect)
}

func tokenFingerprintDialect(src []byte, dialect format.Dialect) []byte {
	if len(src) > 0 && src[0] == ';' && !bytes.HasPrefix(src, []byte(";!;")) {
		return append([]byte{'S'}, src...)
	}
	if comment := incrementCommentStart(src); comment >= 0 && comment < len(src) {
		out := tokenFingerprintCoreDialect(src[:comment], dialect)
		out = append(out, 'C', 0)
		return append(out, commentFingerprint(src[comment:])...)
	}
	return tokenFingerprintCoreDialect(src, dialect)
}

func tokenFingerprintCore(src []byte) []byte {
	return tokenFingerprintCoreDialect(src, format.CommonDialect)
}

func tokenFingerprintCoreDialect(src []byte, dialect format.Dialect) []byte {
	var out bytes.Buffer
	checkedTriviaEnd := 0
	markerSpan := func(start int) int {
		if start < checkedTriviaEnd {
			return start
		}
		end := mandatoryMarkerSpan(src, start)
		if end == start {
			checkedTriviaEnd = len(src) - len(trimLeadingGrammarSpace(src[start:]))
		}
		return end
	}
	for i := 0; i < len(src); {
		if end := markerSpan(i); end > i {
			out.WriteByte('M')
			fingerprintToken(&out, src[i:end])
			i = end
			continue
		}
		if src[i] == 0 {
			out.Write(src[i:])
			return out.Bytes()
		}
		if src[i] == ' ' || src[i] == '\t' {
			for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		}
		start := i
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			_, _, end, ok := formConditional(src, i)
			if ok {
				fingerprint := conditionalFingerprintDialect(src, i, end, dialect)
				fmt.Fprintf(&out, "F%d:", len(fingerprint))
				out.Write(fingerprint)
				i = end + 2
				continue
			}
			i += 2
		} else if src[i] == '"' || src[i] == '\'' {
			quote := src[i]
			i++
			for i < len(src) {
				if src[i] == '\\' && i+1 < len(src) {
					i += 2
					continue
				}
				i++
				if src[i-1] == quote {
					break
				}
			}
		} else if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			end := quotedFormEnd(src, i)
			if end <= i+2 {
				i++
			} else {
				fingerprint := formAtomFingerprintDialect(src[i:end], dialect)
				fmt.Fprintf(&out, "F%d:", len(fingerprint))
				out.Write(fingerprint)
				i = end
				continue
			}
		} else if src[i] == '[' && i+1 < len(src) && src[i+1] == '[' {
			if end := bytes.Index(src[i+2:], []byte("]]")); end >= 0 {
				i += end + 4
			} else {
				i = len(src)
			}
		} else if src[i] >= '0' && src[i] <= '9' {
			i = fingerprintNumberEnd(src, i)
		} else if isLHSIdentifierStart(src[i]) {
			start := i
			i++
			for i < len(src) && isLHSIdentifierByte(src[i]) {
				if bytes.HasPrefix(src[i:], []byte("\u3000")) {
					if markerSpan(i) > i {
						break
					}
					for i < len(src) && bytes.HasPrefix(src[i:], []byte("\u3000")) {
						i += 3
					}
					continue
				}
				i++
			}
			for nul := bytes.IndexByte(src[start:i], 0); nul >= 0; {
				absolute := start + nul
				if !corpusNulEmbeddedInIdentifier(src, absolute) {
					fingerprintToken(&out, src[start:absolute])
					out.Write(src[absolute:])
					return out.Bytes()
				}
				next := bytes.IndexByte(src[absolute+1:i], 0)
				if next < 0 {
					break
				}
				nul = absolute + 1 + next - start
			}
		} else if src[i] == '\\' && i+1 < len(src) {
			i += 2
		} else {
			i++
			if i < len(src) && isRuntimeDoubleFingerprintOperator(src[start], src[i]) {
				i++
			}
		}
		fmt.Fprintf(&out, "%d:", i-start)
		out.Write(src[start:i])
	}
	return out.Bytes()
}

func isRuntimeDoubleFingerprintOperator(first, second byte) bool {
	switch first {
	case '+', '-':
		return second == first
	case '=':
		return second == '='
	case '!':
		return second == '=' || second == '&' || second == '|'
	case '<', '>':
		return second == '=' || second == first
	case '|', '&', '^':
		return second == first
	default:
		return false
	}
}

func fingerprintNumberEnd(src []byte, start int) int {
	i, base := start, 10
	if i+1 < len(src) && src[i] == '0' {
		switch src[i+1] {
		case 'x', 'X':
			base, i = 16, i+2
		case 'b', 'B':
			base, i = 2, i+2
		}
	}
	if base != 10 && i < len(src) && src[i] == '+' {
		i++
	}
	digitStart := i
	for i < len(src) && fingerprintDigit(src[i], base) {
		i++
	}
	if i == digitStart {
		return start + 1
	}
	if i < len(src) && ((base == 10 && (src[i] == 'e' || src[i] == 'E')) || src[i] == 'p' || src[i] == 'P' || (base == 2 && (src[i] == 'e' || src[i] == 'E'))) {
		i++
		if i < len(src) && (src[i] == '+' || src[i] == '-') {
			i++
		}
		for i < len(src) && fingerprintDigit(src[i], base) {
			i++
		}
	}
	return i
}

func fingerprintDigit(b byte, base int) bool {
	if b >= '0' && b <= '9' {
		return int(b-'0') < base
	}
	return base == 16 && (b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F')
}

func quotedFormEnd(src []byte, start int) int {
	end, _ := quotedFormEndComplete(src, start)
	return end
}

func quotedFormEndComplete(src []byte, start int) (int, bool) {
	if start+1 >= len(src) || src[start] != '@' || src[start+1] != '"' {
		return -1, false
	}
	for i := start + 2; i < len(src); {
		switch src[i] {
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				_, _, end, ok := formConditional(src, i)
				if ok {
					i = end + 2
					continue
				}
			}
			if i+1 < len(src) {
				i += 2
			} else {
				return len(src), false
			}
		case '%', '{':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end + 1
			} else {
				return len(src), false
			}
		case '"':
			return i + 1, true
		default:
			i++
		}
	}
	return len(src), false
}

func formIslandEnd(src []byte, start int, close byte) int {
	if close == '{' {
		close = '}'
	}
	depth := 0
	for i := start + 1; i < len(src); {
		switch src[i] {
		case '"':
			i = printVQuotedEnd(src, i)
			continue
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				end := quotedFormEnd(src, i)
				if end <= i+2 {
					return -1
				}
				i = end
				continue
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				_, _, end, ok := formConditional(src, i)
				if !ok {
					return -1
				}
				i = end + 2
				continue
			}
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case '%', '}':
			if depth == 0 && src[i] == close {
				return i
			}
		}
		i++
	}
	return -1
}

func formAtomFingerprint(src []byte) []byte {
	return formAtomFingerprintDialect(src, format.CommonDialect)
}

func formAtomFingerprintDialect(src []byte, dialect format.Dialect) []byte {
	end, complete := quotedFormEndComplete(src, 0)
	if !complete || end != len(src) || end < 3 {
		return append([]byte(nil), src...)
	}
	var out bytes.Buffer
	out.WriteString("Q2:")
	out.Write(src[:2])
	out.Write(formFingerprintDialect(src[2:end-1], dialect))
	out.WriteByte('"')
	return out.Bytes()
}

func conditionalFingerprintDialect(src []byte, start, end int, dialect format.Dialect) []byte {
	question, hash, _, ok := formConditional(src, start)
	if !ok {
		return append([]byte(nil), src[start:end+2]...)
	}
	var out bytes.Buffer
	out.WriteString("C")
	if formConditionalNeedsExactDialect(src[start:end+2], dialect) {
		condition := src[start+2 : question]
		out.WriteByte('R')
		fmt.Fprintf(&out, "%d:", len(condition))
		out.Write(condition)
	} else {
		out.Write(tokenFingerprintDialect(src[start+2:question], dialect))
	}
	out.WriteByte('?')
	if hash >= 0 {
		out.Write(formFingerprintDialect(src[question+1:hash], dialect))
		out.WriteByte('#')
		out.Write(formFingerprintDialect(src[hash+1:end], dialect))
	} else {
		out.Write(formFingerprintDialect(src[question+1:end], dialect))
	}
	out.WriteString("\\@")
	return out.Bytes()
}

func isFingerprintWord(b byte) bool {
	return b >= 0x80 || b == '_' || b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z'
}

func fingerprintToken(out *bytes.Buffer, token []byte) {
	fmt.Fprintf(out, "%d:", len(token))
	out.Write(token)
}
