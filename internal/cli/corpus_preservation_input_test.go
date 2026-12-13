package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func inputExpressionFingerprint(command string, tail []byte, dialect format.Dialect) []byte {
	max := inputExpressionFieldLimit(command, dialect)
	commas := topLevelCommas(tail)
	if len(commas)+1 <= max {
		return expressionFingerprint(tail)
	}
	cut := commas[max-1]
	var out bytes.Buffer
	out.Write(expressionFingerprint(tail[:cut]))
	out.Write(tail[cut:])
	return out.Bytes()
}

func inputExpressionFieldLimit(command string, dialect format.Dialect) int {
	max := 3
	if strings.HasPrefix(command, "T") {
		max = 6
	}
	if dialect == format.Emuera1824 {
		if strings.HasPrefix(command, "T") {
			max = 4
		} else {
			max = 1
		}
	}
	return max
}

func inputFormSuffixOverflow(code []byte, commas []int, allowFullwidth bool) bool {
	fields := len(commas) + 1
	if len(commas) > 0 && len(trimGrammarSpaceBoth(code[commas[len(commas)-1]+1:], allowFullwidth)) == 0 {
		fields--
	}
	return fields > 2
}

func normalizeFullwidthInputTail(command string, tail []byte, dialect format.Dialect) []byte {
	first := inputFormComma(tail)
	if dialect == format.CommonDialect {
		if first >= 0 {
			return tail
		}
		return normalizeFullwidthFormPayloadDialect(tail, dialect)
	}
	if dialect != format.EMEE {
		return normalizeFullwidthFormPayloadDialect(tail, dialect)
	}
	if first < 0 {
		return normalizeFullwidthFormPayloadDialect(tail, dialect)
	}
	suffix := tail[first+1:]
	comment := incrementCommentStart(suffix)
	if comment < 0 || comment > len(suffix) {
		comment = len(suffix)
	}
	code := suffix[:comment]
	commas := topLevelCommas(code)
	if inputFormSuffixOverflow(code, commas, true) {
		cut := first + 1 + commas[1]
		prefix := normalizeFullwidthInputTail(command, tail[:cut], dialect)
		return append(prefix, tail[cut:]...)
	}
	out := make([]byte, 0, len(tail))
	out = append(out, normalizeFullwidthFormPayloadDialect(tail[:first], dialect)...)
	out = append(out, ',')
	field := 0
	for _, comma := range append(commas, len(code)) {
		out = append(out, normalizeFullwidthExpressionSpaces(code[field:comma])...)
		field = comma + 1
		if comma < len(code) {
			out = append(out, ',')
		}
	}
	if comment < len(suffix) {
		out = append(out, suffix[comment:]...)
	}
	return out
}

func normalizeFullwidthInputExpressionTail(command string, tail []byte, dialect format.Dialect) []byte {
	max := inputExpressionFieldLimit(command, dialect)
	commas := topLevelCommas(tail)
	if len(commas)+1 > max {
		cut := commas[max-1]
		out := normalizeFullwidthExpressionSpaces(tail[:cut])
		return append(out, tail[cut:]...)
	}
	return normalizeFullwidthExpressionSpaces(tail)
}

func normalizeFullwidthStructuredExpressionTail(command string, tail []byte, min, max int) []byte {
	comment := incrementCommentStart(tail)
	if comment < 0 || comment > len(tail) {
		comment = len(tail)
	}
	code := tail[:comment]
	parts := splitFingerprintFields(code, topLevelCommas(code))
	trailing := len(parts) > 1 && len(trimGrammarSpaceBoth(parts[len(parts)-1], true)) == 0
	if trailing {
		if !corpusStructuredAllowsTrailing(command) {
			return tail
		}
		parts = parts[:len(parts)-1]
	}
	if len(parts) < min || len(parts) > max {
		return tail
	}
	for _, part := range parts {
		if len(trimCorpusSpace(part)) == 0 {
			return tail
		}
	}
	if !corpusCommandFieldTypesValid(command, parts, format.EMEE, true) {
		return tail
	}
	return normalizeFullwidthExpressionSpaces(tail)
}

func normalizeFullwidthStructuredFormTail(tail []byte, min int) []byte {
	return normalizeFullwidthStructuredFormTailDialect(tail, min, format.CommonDialect)
}

func normalizeFullwidthStructuredFormTailDialect(tail []byte, min int, dialect format.Dialect) []byte {
	if len(trimCorpusSpace(tail)) == 0 && min != 0 {
		return tail
	}
	return normalizeFullwidthFormPayloadDialect(tail, dialect)
}

func inputFingerprint(command string, tail []byte, dialect format.Dialect) []byte {
	first := inputFormComma(tail)
	if dialect == format.CommonDialect {
		if first >= 0 {
			return append([]byte{'R'}, tail...)
		}
		return append([]byte{'F'}, formFingerprintDialect(tail, dialect)...)
	}
	if dialect != format.EMEE {
		return append([]byte{'F'}, formFingerprintDialect(tail, dialect)...)
	}
	if first < 0 {
		return append([]byte{'F'}, formFingerprintDialect(tail, dialect)...)
	}
	suffix := tail[first+1:]
	comment := incrementCommentStart(suffix)
	if comment < 0 || comment > len(suffix) {
		comment = len(suffix)
	}
	code := suffix[:comment]
	commas := topLevelCommas(code)
	if inputFormSuffixOverflow(code, commas, false) {
		return append([]byte{'R'}, tail...)
	}
	var out bytes.Buffer
	out.WriteByte('F')
	out.Write(formFingerprintDialect(tail[:first], dialect))
	field := 0
	for _, comma := range append(commas, len(code)) {
		out.WriteByte(',')
		out.Write(expressionFingerprintDialect(code[field:comma], dialect))
		field = comma + 1
	}
	if comment < len(suffix) {
		out.Write(commentFingerprint(suffix[comment:]))
	}
	return out.Bytes()
}

func inputFormComma(src []byte) int {
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case 0:
			return -1
		case '\\':
			if i+1 >= len(src) || src[i+1] == 0 {
				return -1
			}
			if src[i+1] == '@' {
				_, _, end, ok := formConditional(src, i)
				if !ok {
					return -1
				}
				i = end + 1
				continue
			}
			i++
		case '*', '+', '=', '/', '$':
			if i+2 < len(src) && src[i+1] == src[i] && src[i+2] == src[i] {
				i += 2
			}
		case '%', '{':
			end := formIslandEnd(src, i, src[i])
			if end < 0 {
				return -1
			}
			i = end
		case ',':
			return i
		}
	}
	return -1
}

func isInputCommand(command string, dialect format.Dialect) bool {
	switch command {
	case "INPUTS", "ONEINPUTS":
		return true
	case "BINPUTS", "ONEBINPUTS":
		return dialect == format.EMEE
	default:
		return false
	}
}

func isInputExpressionCommand(command string, dialect format.Dialect) bool {
	switch command {
	case "INPUT", "ONEINPUT", "TINPUT", "TINPUTS", "TONEINPUT", "TONEINPUTS", "BINPUT", "ONEBINPUT":
		return command != "BINPUT" && command != "ONEBINPUT" || dialect == format.EMEE
	case "BINPUTS", "ONEBINPUTS":
		return false
	default:
		return false
	}
}

func corpusInputAllowsTrailing(command string, dialect format.Dialect) bool {
	if dialect != format.CommonDialect && dialect != format.Emuera1824 && dialect != format.EMEE {
		return false
	}
	switch command {
	case "TINPUT", "TINPUTS", "TONEINPUT", "TONEINPUTS":
		return true
	default:
		return false
	}
}
