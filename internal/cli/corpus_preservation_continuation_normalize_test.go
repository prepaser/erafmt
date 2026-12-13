package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func normalizeFullwidthCommandTailForBoundary(command string, tail []byte, dialect format.Dialect) []byte {
	switch {
	case isPrintVCommandDialect(command, dialect):
		return normalizeFullwidthPrintVTail(tail)
	case command == "STRFORM" || isPrintFormsCommandDialect(command, dialect):
		return normalizeFullwidthPrintFormsTail(tail)
	case isGraphicsCommand(command):
		return normalizeFullwidthExpressionSpaces(tail)
	default:
		return normalizeFullwidthExpressionSpaces(tail)
	}
}

type continuationFormFrame struct {
	delimiter   byte
	conditional bool
	depth       int
}

type continuationFormState struct {
	continuationFormFrame
	code   bool
	quote  byte
	frames []continuationFormFrame
}

func normalizeContinuationFormTextState(row []byte, allowFullwidth bool, state continuationFormState) ([]byte, continuationFormState) {
	out := make([]byte, 0, len(row))
	pendingSpace := false
	for i := 0; i < len(row); {
		inside := state.delimiter != 0
		if state.quote != 0 {
			if row[i] == '\\' && i+1 < len(row) {
				out = append(out, row[i:i+2]...)
				i += 2
			} else {
				out = append(out, row[i])
				if row[i] == state.quote {
					state.quote = 0
				}
				i++
			}
			pendingSpace = false
			continue
		}
		if row[i] == '@' && i+1 < len(row) && row[i+1] == '"' && (inside || len(state.frames) == 0) {
			state.frames = append(state.frames, state.continuationFormFrame)
			state.continuationFormFrame = continuationFormFrame{}
			out = append(out, row[i:i+2]...)
			i += 2
			pendingSpace = false
			continue
		}
		if row[i] == '"' && !inside && len(state.frames) != 0 {
			last := len(state.frames) - 1
			state.continuationFormFrame = state.frames[last]
			state.frames = state.frames[:last]
			out = append(out, row[i])
			i++
			pendingSpace = false
			continue
		}
		if row[i] == '"' && (inside || state.code && len(state.frames) == 0) || inside && row[i] == '\'' {
			state.quote = row[i]
			out = append(out, row[i])
			i++
			pendingSpace = false
			continue
		}
		if row[i] == '\\' && i+1 < len(row) {
			opening := !inside && row[i+1] == '@' && !state.conditional
			if !inside && row[i+1] == '@' {
				state.conditional = opening
				if opening {
					state.delimiter, state.depth = '?', 0
				}
			}
			out = append(out, row[i:i+2]...)
			i += 2
			if opening {
				for i < len(row) && isContinuationFormSpace(row[i:], allowFullwidth) {
					i += continuationFormSpaceSize(row[i:], allowFullwidth)
				}
			}
			pendingSpace = false
			continue
		}
		if !inside && (row[i] == '{' || row[i] == '%') {
			state.delimiter = row[i]
			out = append(out, row[i])
			i++
			for i < len(row) && isContinuationFormSpace(row[i:], allowFullwidth) {
				i += continuationFormSpaceSize(row[i:], allowFullwidth)
			}
			pendingSpace = false
			continue
		}
		if state.delimiter == '?' {
			switch row[i] {
			case '(', '[':
				state.depth++
			case ')', ']':
				if state.depth > 0 {
					state.depth--
				}
			}
		}
		if inside && (state.delimiter == '{' && row[i] == '}' || state.delimiter == '%' && row[i] == '%' || state.delimiter == '?' && state.depth == 0 && row[i] == '?') {
			for len(out) != 0 && isContinuationFormSpace(out[len(out)-1:], allowFullwidth) {
				out = out[:len(out)-continuationFormSpaceSize(out[len(out)-1:], allowFullwidth)]
			}
			out = append(out, row[i])
			i++
			state.delimiter = 0
			pendingSpace = false
			continue
		}
		if inside && isContinuationFormSpace(row[i:], allowFullwidth) {
			i += continuationFormSpaceSize(row[i:], allowFullwidth)
			continue
		}
		if inside && strings.ContainsRune("+-*/=&|^", rune(row[i])) {
			for len(out) != 0 && isContinuationFormSpace(out[len(out)-1:], allowFullwidth) {
				out = out[:len(out)-continuationFormSpaceSize(out[len(out)-1:], allowFullwidth)]
			}
			unary := len(out) == 0 || out[len(out)-1] == '{' || strings.ContainsRune("+-*/=&|^,", rune(out[len(out)-1]))
			if !unary {
				out = append(out, ' ')
			}
			out = append(out, row[i])
			pendingSpace = !unary
			i++
			continue
		}
		if inside && pendingSpace && (row[i] == '"' || row[i] == '\'' || isFingerprintWord(row[i]) || row[i] >= '0' && row[i] <= '9') {
			out = append(out, ' ')
			pendingSpace = false
		}
		out = append(out, row[i])
		i++
	}
	return out, state
}

func isContinuationFormSpace(src []byte, allowFullwidth bool) bool {
	return len(src) != 0 && (src[0] == ' ' || src[0] == '\t' || allowFullwidth && bytes.HasPrefix(src, []byte("\u3000")))
}

func continuationFormSpaceSize(src []byte, allowFullwidth bool) int {
	if allowFullwidth && bytes.HasPrefix(src, []byte("\u3000")) {
		return 3
	}
	return 1
}

func continuationInputBoundaryFingerprint(rows []checkedLine, dialect format.Dialect, allowFullwidth bool) []byte {
	commandRow := -1
	for i, row := range rows {
		if len(trimGrammarSpace(row.body, allowFullwidth)) != 0 {
			commandRow = i
			break
		}
	}
	out := []byte{'B'}
	for i, row := range rows {
		head := trimGrammarSpace(row.body, allowFullwidth)
		if allowFullwidth && i == commandRow {
			word, end := firstWord(head)
			if end > 0 {
				command := strings.ToUpper(string(word))
				tail := normalizeFullwidthCommandGap(head[end:])
				if isInputCommand(command, dialect) {
					tail = normalizeFullwidthInputTail(command, tail, dialect)
				} else {
					tail = normalizeFullwidthInputExpressionTail(command, tail, dialect)
				}
				head = append(append([]byte(nil), word...), tail...)
			}
		} else if allowFullwidth {
			head = normalizeFullwidthFormPayload(head)
		}
		out = appendPreservedField(out, expressionFingerprint(head))
	}
	return out
}

func normalizeFormContinuationRow(row []byte, allowFullwidth bool) []byte {
	trivia := func(src []byte) bool {
		return src[0] == ' ' || src[0] == '\t' || allowFullwidth && bytes.HasPrefix(src, []byte("\u3000"))
	}
	trimRight := func(src []byte) []byte {
		for len(src) != 0 {
			if src[len(src)-1] == ' ' || src[len(src)-1] == '\t' {
				src = src[:len(src)-1]
				continue
			}
			if allowFullwidth && len(src) >= 3 && bytes.HasSuffix(src, []byte("\u3000")) {
				src = src[:len(src)-3]
				continue
			}
			break
		}
		return src
	}
	out := make([]byte, 0, len(row))
	for i := 0; i < len(row); {
		if row[i] == '"' || row[i] == '\'' {
			end := printVQuotedEnd(row, i)
			out = append(out, row[i:end]...)
			i = end
			continue
		}
		if row[i] == '{' {
			out = append(out, row[i])
			i++
			for i < len(row) && trivia(row[i:]) {
				if row[i] == ' ' || row[i] == '\t' {
					i++
				} else {
					i += 3
				}
			}
			continue
		}
		if row[i] == '}' {
			out = trimRight(out)
			out = append(out, row[i])
			i++
			continue
		}
		out = append(out, row[i])
		i++
	}
	trimmed := trimRight(out)
	if len(trimmed) != 0 {
		last := trimmed[len(trimmed)-1]
		if strings.ContainsRune("+-*/%=&|^", rune(last)) {
			trimmed = trimRight(trimmed[:len(trimmed)-1])
			trimmed = append(trimmed, last)
		}
	}
	return trimmed
}

func normalizeFullwidthContinuationRow(row []byte, kind string, dialect format.Dialect) []byte {
	switch kind {
	case "form", "form-any":
		return normalizeFullwidthFormPayloadDialect(row, dialect)
	case "comment":
		return row
	default:
		return normalizeFullwidthExpressionSpacesDialect(row, dialect)
	}
}

func normalizeFullwidthVoidCommand(head []byte) []byte {
	word, end := firstWord(head)
	if end == 0 {
		return head
	}
	tail := normalizeFullwidthCommandGap(head[end:])
	comment := incrementCommentStart(tail)
	if comment < 0 || comment >= len(tail) {
		return append(append([]byte(nil), word...), tail...)
	}
	code := bytes.TrimRight(tail[:comment], " \t")
	out := append(append([]byte(nil), word...), code...)
	out = append(out, ' ')
	return append(out, continuationCommentFingerprint(tail[comment:])...)
}

func normalizeFullwidthContinuationCommand(head []byte, kind string, dialect format.Dialect) []byte {
	word, end := firstWord(head)
	if end == 0 {
		return head
	}
	command := strings.ToUpper(string(word))
	tail := normalizeFullwidthCommandGap(head[end:])
	switch kind {
	case "print-v":
		tail = normalizeFullwidthPrintVTail(tail)
	case "form":
		tail = normalizeFullwidthFormPayloadDialect(tail, dialect)
	case "form-any":
		tail = normalizeFullwidthStructuredFormTailDialect(tail, 1, dialect)
	case "input":
		if isInputCommand(command, dialect) {
			tail = normalizeFullwidthInputTail(command, tail, dialect)
		} else {
			tail = normalizeFullwidthInputExpressionTail(command, tail, dialect)
		}
	case "expression":
		if _, min, max, ok := corpusStructuredCommand(command, dialect); ok {
			tail = normalizeFullwidthStructuredExpressionTail(command, tail, min, max)
		} else {
			tail = normalizeFullwidthExpressionSpacesDialect(tail, dialect)
		}
	case "graphics", "keyword-value", "variable", "times", "method":
		tail = normalizeFullwidthExpressionSpacesDialect(tail, dialect)
	case "printforms-literal", "strform-literal":
		tail = normalizeFullwidthPrintFormsTailDialect(tail, dialect)
	}
	canonical := append([]byte(nil), word...)
	return append(canonical, tail...)
}
