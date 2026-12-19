package cli

import (
	"bytes"
	"strings"

	"github.com/prepaser/erafmt/internal/format"
)

func commandTail(tail []byte) []byte {
	if len(tail) == 0 || (tail[0] != ' ' && tail[0] != '\t') || mandatoryMarkerSpan(tail, 0) > 0 {
		return tail
	}
	tail = bytes.TrimLeft(tail, " \t")
	if len(tail) == 0 {
		return []byte{' '}
	}
	return append([]byte{' '}, tail...)
}

func isExpressionLikeCommand(command string) bool {
	switch command {
	case "RETURN", "REDRAW", "CLEARLINE", "CUPCHECK", "CALLTRAIN", "DOTRAIN", "DELDATA", "RESET_STAIN", "FORCEKANA", "SKIPDISP", "SKIPLOG", "PRINT_ABL", "PRINT_TALENT", "PRINT_MARK", "PRINT_EXP", "PRINT_PALAM", "RETURNF", "PRINTS", "PRINTSL", "PRINTSW", "PRINTSK", "PRINTSKL", "PRINTSKW", "PRINTSD", "PRINTSDL", "PRINTSDW", "PRINTSINGLES", "PRINTSINGLEVK", "PRINTSINGLEVD", "PRINTSINGLESK", "PRINTSINGLESD", "PRINTFORMS", "PRINTFORMSL", "PRINTFORMSW", "PRINTFORMSK", "PRINTFORMSKL", "PRINTFORMSKW", "PRINTFORMSD", "PRINTFORMSDL", "PRINTFORMSDW", "PRINTSINGLEFORMS", "PRINTSINGLEFORMSK", "PRINTSINGLEFORMSD", "FOR", "SETBIT", "CLEARBIT", "INVERTBIT", "VARSET", "CVARSET", "POWER", "CALL", "CALLF", "CALLSHARP", "JUMP", "GOTO", "TRYCALL", "TRYJUMP", "TRYGOTO", "TRYCALLF", "TRYCCALL", "TRYCJUMP", "TRYCGOTO", "TRYCALLLIST", "TRYJUMPLIST", "TRYGOTOLIST", "FUNC", "ELSE", "ELSEIF", "ENDIF", "CASEELSE", "ENDSELECT", "REND", "NEXT", "WEND", "ENDLOOP", "CONTINUE", "BREAK", "CATCH", "ENDCATCH", "ENDDATA", "ENDLIST", "ENDFUNC", "ENDNOSKIP":
		return true
	default:
		return false
	}
}

func isExpressionCommand(command string) bool {
	switch command {
	case "IF", "ELSEIF", "SIF", "WHILE", "REPEAT", "LOOP", "SELECTCASE", "CASE":
		return true
	default:
		return false
	}
}

func assignmentLHS(src []byte) bool {
	src = bytes.Trim(src, " \t")
	if len(src) == 0 || !isLHSIdentifierStart(src[0]) {
		return false
	}
	i := 1
	for i < len(src) && isLHSIdentifierByte(src[i]) {
		i++
	}
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i < len(src) && src[i] == '@' {
		i++
		for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
		if i == len(src) || !isLHSIdentifierStart(src[i]) {
			return false
		}
		i++
		for i < len(src) && isLHSIdentifierByte(src[i]) {
			i++
		}
		for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
	}
	if i == len(src) {
		return true
	}
	if src[i] != ':' && src[i] != '[' {
		return false
	}
	var delimiters []byte
	for i < len(src) {
		switch src[i] {
		case ' ', '\t':
			i++
		case '"':
			end := printVQuotedEnd(src, i)
			if end <= i || end > len(src) || src[end-1] != '"' {
				return false
			}
			i = end
		case '@':
			refStart := i + 1
			for refStart < len(src) && (src[refStart] == ' ' || src[refStart] == '\t') {
				refStart++
			}
			if refStart >= len(src) {
				return false
			}
			if isLHSIdentifierStart(src[refStart]) {
				i = refStart + 1
				for i < len(src) && isLHSIdentifierByte(src[i]) {
					i++
				}
				continue
			}
			if src[i+1] != '"' {
				return false
			}
			end := quotedFormEnd(src, i)
			if end <= i+2 || end > len(src) || src[end-1] != '"' {
				return false
			}
			i = end
		case '(':
			delimiters = append(delimiters, ')')
			i++
		case '[':
			delimiters = append(delimiters, ']')
			i++
		case ')', ']':
			if len(delimiters) == 0 || delimiters[len(delimiters)-1] != src[i] {
				return false
			}
			delimiters = delimiters[:len(delimiters)-1]
			i++
		case '\\', '\'', ';', '$', '{', '}':
			return false
		default:
			if src[i] < 0x20 {
				return false
			}
			i++
		}
	}
	return len(delimiters) == 0
}

func isLHSIdentifierStart(b byte) bool {
	if b == 0 || b == '\r' || b == '\n' {
		return false
	}
	if b >= '0' && b <= '9' {
		return false
	}
	switch b {
	case ' ', '\t', '+', '-', '*', '/', '%', '=', '!', '<', '>', '|', '&', '^', '~', '?', '#', ')', '}', ']', ',', ':', '(', '{', '[', '$', '\\', '\'', '"', '@', '.', ';':
		return false
	default:
		return true
	}
}

func isLHSIdentifierByte(b byte) bool {
	return b == 0 || isLHSIdentifierStart(b) || b >= '0' && b <= '9'
}

func corpusStatementNulBoundary(command string, tail []byte, dialect format.Dialect, allowFullwidth bool) int {
	if bytes.IndexByte(tail, 0) < 0 || corpusUnavailableCommandForFingerprint(command, dialect) || isRawCommand(command, dialect) {
		return -1
	}
	if isPlainCallCommand(command) || isFormCallCommand(command) {
		delimiter := plainCallDelimiter(tail, 0)
		if isFormCallCommand(command) {
			delimiter = formCallDelimiter(tail, 0)
		}
		targetEnd := len(tail)
		if delimiter >= 0 {
			targetEnd = delimiter
		}
		nul := bytes.IndexByte(tail[:targetEnd], 0)
		if isFormCallCommand(command) {
			nul = corpusFormNulBoundaryMode(tail[:targetEnd], allowFullwidth)
		}
		if nul >= 0 {
			return nul
		}
		if delimiter < 0 || tail[delimiter] == ';' {
			return -1
		}
		if nul = corpusExpressionNulBoundaryMode(tail[delimiter:], false, allowFullwidth); nul >= 0 {
			return delimiter + nul
		}
		return -1
	}
	if isInputCommand(command, dialect) && dialect == format.EMEE {
		if commas := formTopLevelCommas(tail); len(commas) != 0 {
			first := commas[0]
			if nul := corpusFormNulBoundaryMode(tail[:first], allowFullwidth); nul >= 0 {
				return nul
			}
			if nul := corpusExpressionNulBoundaryMode(tail[first+1:], false, allowFullwidth); nul >= 0 {
				return first + 1 + nul
			}
			return -1
		}
	}
	if isFormCommandDialect(command, dialect) || isInputCommand(command, dialect) {
		return corpusFormNulBoundaryMode(tail, allowFullwidth)
	}
	if kind, _, _, ok := corpusStructuredCommand(command, dialect); ok && kind == "form-any" {
		return corpusFormNulBoundaryMode(tail, allowFullwidth)
	}
	if isPrintVCommandDialect(command, dialect) {
		return corpusExpressionNulBoundaryMode(tail, true, allowFullwidth)
	}
	return corpusExpressionNulBoundaryMode(tail, false, allowFullwidth)
}

func corpusExpressionNulBoundary(src []byte) int {
	return corpusExpressionNulBoundaryMode(src, false, false)
}

func corpusExpressionNulBoundaryMode(src []byte, printV, allowFullwidth bool) int {
	if bytes.IndexByte(src, 0) < 0 {
		return -1
	}
	for i := 0; i < len(src); {
		switch src[i] {
		case 0:
			if !corpusNulEmbeddedInIdentifierMode(src, i, allowFullwidth) {
				return i
			}
		case '"', '\'':
			if printV && src[i] == '\'' {
				i = printVAtomEnd(src, i)
			} else {
				i = printVQuotedEnd(src, i)
			}
			continue
		case '@':
			if i+1 < len(src) && src[i+1] == '"' {
				i = quotedFormEnd(src, i)
				continue
			}
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 2
					continue
				}
			}
		case ';':
			if bytes.HasPrefix(src[i:], []byte(";!;")) {
				i += 3
				continue
			}
			return -1
		}
		i++
	}
	return -1
}

func corpusFormNulBoundary(src []byte) int {
	return corpusFormNulBoundaryMode(src, false)
}

func corpusFormNulBoundaryMode(src []byte, allowFullwidth bool) int {
	if bytes.IndexByte(src, 0) < 0 {
		return -1
	}
	for i := 0; i < len(src); {
		switch src[i] {
		case 0:
			return i
		case '\\':
			if i+1 < len(src) && src[i+1] == '@' {
				if question, hash, end, ok := formConditional(src, i); ok {
					if nul := corpusExpressionNulBoundaryMode(src[i+2:question], false, allowFullwidth); nul >= 0 {
						return i + 2 + nul
					}
					branchEnd := end
					if hash >= 0 {
						branchEnd = hash
					}
					if nul := corpusFormNulBoundaryMode(src[question+1:branchEnd], allowFullwidth); nul >= 0 {
						return question + 1 + nul
					}
					if hash >= 0 {
						if nul := corpusFormNulBoundaryMode(src[hash+1:end], allowFullwidth); nul >= 0 {
							return hash + 1 + nul
						}
					}
					i = end + 2
					continue
				}
			}
			if i+1 < len(src) && src[i+1] != 0 {
				i += 2
				continue
			}
		case '{', '%':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				if nul := corpusExpressionNulBoundaryMode(src[i+1:end], false, allowFullwidth); nul >= 0 {
					return i + 1 + nul
				}
				i = end + 1
				continue
			}
		}
		i++
	}
	return -1
}

func corpusNulEmbeddedInIdentifier(src []byte, index int) bool {
	return corpusNulEmbeddedInIdentifierMode(src, index, false)
}

func corpusNulEmbeddedInIdentifierMode(src []byte, index int, allowFullwidth bool) bool {
	if index <= 0 || !isLHSIdentifierByte(src[index-1]) {
		return false
	}
	start := index - 1
	for start >= 0 {
		if allowFullwidth && start >= 2 && bytes.Equal(src[start-2:start+1], []byte("\u3000")) {
			break
		}
		if src[start] == 0 {
			start--
			continue
		}
		if !isLHSIdentifierByte(src[start]) {
			break
		}
		start--
	}
	tokenStart := start + 1
	if tokenStart >= index {
		return false
	}
	if isLHSIdentifierStart(src[tokenStart]) {
		return true
	}
	if src[tokenStart] < '0' || src[tokenStart] > '9' {
		return false
	}
	end, _ := printVRuntimeNumberEnd(src, tokenStart)
	return end < index
}

func incrementFingerprint(src []byte) ([]byte, bool) {
	comment := incrementCommentStart(src)
	code := src[:comment]
	var suffix []byte
	suffixBoundary := false
	for offset := 0; offset < len(code); {
		rel := bytes.IndexByte(code[offset:], 0)
		if rel < 0 {
			break
		}
		nul := offset + rel
		if incrementBoundaryBeforeNUL(code[:nul]) {
			suffix = append([]byte(nil), src[nul:]...)
			suffixBoundary = true
			code = code[:nul]
			comment = len(src)
			break
		}
		offset = nul + 1
	}
	code = bytes.TrimRight(code, " \t")
	if len(code) < 2 {
		return nil, false
	}
	op := code[len(code)-2:]
	lhs := code[:len(code)-2]
	prefix := false
	if bytes.Equal(code[:2], []byte("++")) || bytes.Equal(code[:2], []byte("--")) {
		op, lhs, prefix = code[:2], code[2:], true
	}
	if !bytes.Equal(op, []byte("++")) && !bytes.Equal(op, []byte("--")) || !assignmentLHS(lhs) {
		return nil, false
	}
	out := []byte{'I', 0}
	if prefix {
		out = append(out, 'P')
	} else {
		out = append(out, 'S')
	}
	out = append(out, 0)
	out = append(out, tokenFingerprint(lhs)...)
	out = append(out, 0)
	out = append(out, op...)
	if suffixBoundary {
		out = append(out, suffix...)
	}
	if comment < len(src) {
		out = append(out, 0)
		out = append(out, commentFingerprint(src[comment:])...)
	}
	return out, true
}

func incrementBoundaryBeforeNUL(code []byte) bool {
	trimmed := bytes.TrimRight(code, " \t")
	if len(trimmed) < 2 {
		return false
	}
	if bytes.HasPrefix(trimmed, []byte("++")) || bytes.HasPrefix(trimmed, []byte("--")) {
		return incrementPrefixOperandBoundary(trimmed[2:], len(trimmed) != len(code))
	}
	if bytes.HasSuffix(trimmed, []byte("++")) || bytes.HasSuffix(trimmed, []byte("--")) {
		return assignmentLHS(trimmed[:len(trimmed)-2])
	}
	return false
}

func incrementPrefixOperandBoundary(operand []byte, separated bool) bool {
	operand = bytes.TrimRight(operand, " \t")
	if !assignmentLHS(operand) || len(operand) == 0 {
		return false
	}
	if separated {
		return true
	}
	if bytes.ContainsAny(operand[len(operand)-1:], ")]") || operand[len(operand)-1] == '"' {
		return true
	}
	if operand[len(operand)-1] < '0' || operand[len(operand)-1] > '9' {
		return false
	}
	return bytes.ContainsAny(operand, ":[")
}

func incrementCommentStart(src []byte) int {
	for i := 0; i < len(src); i++ {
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
			if i+1 < len(src) && src[i+1] == '@' {
				if _, _, end, ok := formConditional(src, i); ok {
					i = end + 1
					continue
				}
			}
		case ';':
			if bytes.HasPrefix(src[i:], []byte(";!;")) {
				i += 2
				continue
			}
			return i
		}
	}
	return len(src)
}

func joinFingerprint(head, tail []byte) []byte {
	out := append([]byte(nil), head...)
	out = append(out, 0)
	return append(out, tail...)
}

func commentFingerprint(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	if corpusProtectedComment(src) && !ordinaryInlineDoubleSemicolon(src) {
		return append([]byte(nil), src...)
	}
	rest := bytes.TrimLeft(bytes.TrimRight(src[1:], " \t"), " \t")
	out := []byte{';'}
	if len(rest) != 0 {
		out = append(out, ' ')
	}
	return append(out, rest...)
}

func ordinaryInlineDoubleSemicolon(src []byte) bool {
	if len(src) < 2 || src[0] != ';' {
		return false
	}
	if src[1] == ';' {
		return len(src) == 2 || src[2] != ';'
	}
	i := 1
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i > 1 && i < len(src) && src[i] == ';' && (i+1 == len(src) || src[i+1] != ';')
}

func standaloneCommentFingerprint(src []byte) []byte {
	if len(src) == 0 {
		return nil
	}
	rest := bytes.TrimLeft(bytes.TrimRight(src[1:], " \t"), " \t")
	out := []byte{';'}
	if len(rest) != 0 {
		out = append(out, ' ')
	}
	return append(out, rest...)
}

func corpusProtectedComment(src []byte) bool {
	if len(src) == 0 || src[0] != ';' {
		return false
	}
	text := bytes.TrimLeft(src[1:], " \t")
	if len(text) == 0 || bytes.HasPrefix(text, []byte("[[")) {
		return len(text) != 0
	}
	if text[0] == '[' || text[0] == '@' || text[0] == '#' || text[0] == '!' || text[0] == '^' || text[0] == ';' {
		return true
	}
	if bytes.ContainsRune(text, '|') {
		return true
	}
	for _, r := range string(text) {
		if r >= 0x2500 && r <= 0x257f {
			return true
		}
	}
	isDecorative := func(b byte) bool {
		switch b {
		case '-', '=', '~', '*', '+', '#', '|', '/', '\\':
			return true
		default:
			return false
		}
	}
	if !isDecorative(text[0]) {
		return false
	}
	n := 0
	for n < len(text) && isDecorative(text[n]) {
		n++
	}
	return n >= 3
}

func assignmentPreservationFingerprint(src []byte, dialect format.Dialect, fullwidth bool, declarations *corpusDeclarations) (string, []byte) {
	index, operator := assignmentOperator(src)
	if index < 0 {
		return "", nil
	}
	left := src[:index]
	if fullwidth {
		left = normalizeFullwidthExpressionSpaces(left)
	}
	if !assignmentLHS(left) {
		return "", nil
	}
	kind := "assignment"
	op := src[index : index+operator]
	right := bytes.TrimLeft(src[index+operator:], " \t")
	if string(op) != "=" && string(op) != "==" {
		if fullwidth {
			right = normalizeFullwidthExpressionSpaces(right)
		}
		right = expressionFingerprint(right)
	} else if corpusNumericAssignmentDestination(left, declarations, dialect) {
		code := trimGrammarSpaceRight(right[:incrementCommentStart(right)], fullwidth)
		if mandatoryMarkerIndex(code) < 0 {
			kind = "numeric-assignment"
			suffix := right[len(code):]
			if fullwidth {
				code = normalizeFullwidthExpressionSpacesDialect(code, dialect)
			}
			right = appendPreservedField(expressionFingerprintDialect(code, dialect), suffix)
		}
	}
	out := append(tokenFingerprint(left), 0)
	out = append(out, op...)
	out = append(out, 0)
	return kind, append(out, right...)
}

func corpusNumericAssignmentDestination(src []byte, declarations *corpusDeclarations, dialect format.Dialect) bool {
	name, indexes, indexed := bytes.Cut(src, []byte(":"))
	if indexed && corpusFieldMayExpand(indexes, dialect) {
		return false
	}
	key := string(trimCorpusSpace(name))
	if corpusNameKnown(corpusReadOnlyBuiltinVariableSet, key) {
		return false
	}
	var parts [][]byte
	if indexed {
		parts = splitFingerprintFields(indexes, topLevelSeparators(indexes, ':', true))
	}
	count := len(parts)
	var rank uint8
	var private bool
	if declarations != nil {
		if v := declarations.shadows; v != nil && (v.unknown || v.names[strings.ToUpper(key)]) {
			return false
		}
		rank, private = declarations.numeric[key]
	}
	for i, part := range parts {
		if len(corpusStripOuterParens(part)) == 0 {
			return false
		}
		if corpusProvenValueType(part, dialect) == corpusValueString && (private || !corpusStringAssignmentIndex(key, i, count, dialect)) {
			return false
		}
	}
	if private {
		return int(rank) == max(1, count)
	}
	if !(len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z') && !corpusNameKnown(corpusNumericBuiltinVariableSet, key) {
		return false
	}
	switch key {
	case "CDFLAG", "TA", "TB":
		return count == 3
	case "DA", "DB", "DC", "DD", "DE", "DITEMTYPE":
		return count == 2
	case "ISASSI", "NO":
		return count <= 1
	}
	return count <= 1 || count == 2 && corpusNameKnown(corpusCharacterBuiltinVariableSet, key)
}

func corpusStringAssignmentIndex(key string, index, count int, dialect format.Dialect) bool {
	switch key {
	case "ITEM", "ITEMSALES", "LOSEBASE", "UP", "DOWN", "FLAG", "TFLAG", "GLOBAL":
		return index == 0
	case "DAY", "TIME", "MONEY":
		return dialect == format.EMEE && index == 0
	case "CDFLAG":
		return index > 0
	case "ISASSI", "NO":
		return false
	}
	return corpusNameKnown(corpusCharacterBuiltinVariableSet, key) && index == count-1
}

func assignmentOperator(src []byte) (int, int) {
	operators := []string{"<<=", ">>=", "+=", "-=", "*=", "/=", "%=", "|=", "&=", "^=", "'=", "==", "="}
	quoted := byte(0)
	depth := 0
	for i := 0; i < len(src); i++ {
		if quoted != 0 {
			if src[i] == '\\' {
				i++
			} else if src[i] == quoted {
				quoted = 0
			}
			continue
		}
		if src[i] == '"' || src[i] == '\'' {
			if src[i] == '\'' && i+1 < len(src) && src[i+1] == '=' {
				return i, 2
			}
			quoted = src[i]
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			if end := quotedFormEnd(src, i); end > i+2 && end <= len(src) {
				i = end - 1
			}
			continue
		}
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			if _, _, end, ok := formConditional(src, i); ok {
				i = end + 1
				continue
			}
		}
		if src[i] == ';' {
			return -1, 0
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
		}
		if depth != 0 {
			continue
		}
		for _, operator := range operators {
			if operator == "=" && i > 0 && strings.ContainsRune("<>!", rune(src[i-1])) {
				continue
			}
			if bytes.HasPrefix(src[i:], []byte(operator)) {
				return i, len(operator)
			}
		}
	}
	return -1, 0
}

func expressionFingerprint(src []byte) []byte {
	return expressionFingerprintDialect(src, format.CommonDialect)
}

func expressionFingerprintDialect(src []byte, dialect format.Dialect) []byte {
	if nul := corpusExpressionNulBoundary(src); nul >= 0 {
		return appendPreservedField(appendPreservedField([]byte{'N'}, expressionFingerprintDialect(src[:nul], dialect)), src[nul:])
	}
	if len(src) > 0 && src[0] == ';' && !bytes.HasPrefix(src, []byte(";!;")) {
		return append([]byte{'S'}, src...)
	}
	if comment := incrementCommentStart(src); comment >= 0 && comment < len(src) {
		out := tokenFingerprintDialect(src[:comment], dialect)
		out = append(out, 'C', 0)
		return append(out, commentFingerprint(src[comment:])...)
	}
	return tokenFingerprintDialect(src, dialect)
}

func corpusHalfSpace(b byte) bool { return b == ' ' || b == '\t' }

func splitFingerprintFields(src []byte, commas []int) [][]byte {
	fields := make([][]byte, 0, len(commas)+1)
	start := 0
	for _, comma := range commas {
		fields = append(fields, src[start:comma])
		start = comma + 1
	}
	return append(fields, src[start:])
}

func topLevelCommas(src []byte) []int {
	return topLevelSeparators(src, ',', true)
}

func formTopLevelCommas(src []byte) []int {
	return topLevelSeparators(src, ',', false)
}

func topLevelSeparators(src []byte, separator byte, skipQuotes bool) []int {
	positions := make([]int, 0, 2)
	depth := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '"':
			if skipQuotes {
				i = printVQuotedEnd(src, i) - 1
			}
		case '@':
			if skipQuotes && i+1 < len(src) && src[i+1] == '"' {
				end := quotedFormEnd(src, i)
				if end > i+2 && end <= len(src) {
					i = end - 1
				}
			}
		case '\\':
			if i+1 < len(src) {
				if src[i+1] == '@' {
					if _, _, end, ok := formConditional(src, i); ok {
						i = end + 1
						continue
					}
				}
				i++
			}
		case '%':
			if !skipQuotes {
				if end := formIslandEnd(src, i, src[i]); end >= 0 {
					i = end
				}
			}
		case '{':
			if end := formIslandEnd(src, i, src[i]); end >= 0 {
				i = end
			} else {
				depth++
			}
		case ';':
			if bytes.HasPrefix(src[i:], []byte(";!;")) {
				i += 2
				continue
			}
			return positions
		case '(', '[':
			depth++
		case ')', ']':
			if depth > 0 {
				depth--
			}
		case separator:
			if depth == 0 {
				positions = append(positions, i)
			}
		}
	}
	return positions
}

func normalizeFullwidthExpressionSpaces(src []byte) []byte {
	return normalizeFullwidthExpressionSpacesDialect(src, format.CommonDialect)
}

func normalizeFullwidthExpressionSpacesDialect(src []byte, dialect format.Dialect) []byte {
	if comment := incrementCommentStart(src); comment >= 0 && comment < len(src) {
		out := normalizeFullwidthExpressionBodyDialect(src[:comment], dialect)
		return append(out, src[comment:]...)
	}
	return normalizeFullwidthExpressionBodyDialect(src, dialect)
}

func normalizeFullwidthExpressionBodyDialect(src []byte, dialect format.Dialect) []byte {
	out := make([]byte, 0, len(src))
	for i := 0; i < len(src); {
		if end := mandatoryMarkerSpan(src, i); end > i {
			out = append(out, src[i:end]...)
			i = end
			continue
		}
		if rest := trimLeadingGrammarSpace(src[i:]); len(rest) != len(src)-i {
			end := len(src) - len(rest)
			for i < end {
				if bytes.HasPrefix(src[i:], []byte("\u3000")) {
					out = append(out, ' ')
					i += 3
				} else {
					out = append(out, src[i])
					i++
				}
			}
			continue
		}
		if src[i] == '@' && i+1 < len(src) && src[i+1] == '"' {
			end := quotedFormEnd(src, i)
			if end > i+2 && end <= len(src) {
				out = append(out, normalizeFullwidthFormAtomDialect(src[i:end], dialect)...)
				i = end
				continue
			}
		}
		if src[i] == 0 {
			if !corpusNulEmbeddedInIdentifier(src, i) {
				out = append(out, src[i:]...)
				return out
			}
			out = append(out, src[i])
			i++
			continue
		}
		if src[i] == '\\' && i+1 < len(src) && src[i+1] == '@' {
			_, _, end, ok := formConditional(src, i)
			if ok {
				out = append(out, normalizeFullwidthConditionalDialect(src[i:end+2], dialect)...)
				i = end + 2
				continue
			}
		}
		if src[i] == '[' && i+1 < len(src) && src[i+1] == '[' {
			if end := bytes.Index(src[i+2:], []byte("]]")); end >= 0 {
				end += i + 4
				out = append(out, src[i:end]...)
				i = end
				continue
			}
		}
		if src[i] == '"' || src[i] == '\'' {
			quote := src[i]
			start := i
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
			out = append(out, src[start:i]...)
			continue
		}
		out = append(out, src[i])
		i++
	}
	return out
}
