package format

import (
	"bytes"

	"github.com/prepaser/erafmt/internal/erabasic"
)

func (p *formatter) syntaxRegistered(i int, head []byte, base int, command string, wordEnd int) (int, bool) {
	spec, ok := erabasic.RegisteredCommandSpec(command, p.Dialect)
	if !ok {
		return -1, false
	}
	switch spec.Mode {
	case erabasic.RegisteredRaw:
		p.syntaxOpaque(i)
		return -1, true
	case erabasic.RegisteredNoArg:
		return p.syntaxRegisteredNoArg(i, head, base, wordEnd), true
	case erabasic.RegisteredForm:
		return p.syntaxRegisteredForm(i, head, base, wordEnd, spec), true
	case erabasic.RegisteredPrintV:
		return p.syntaxRegisteredPrintV(i, head, base, wordEnd), true
	case erabasic.RegisteredInputS:
		return p.syntaxRegisteredInputS(i, head, base, wordEnd), true
	case erabasic.RegisteredArraySort:
		return p.syntaxRegisteredArraySort(i, head, base, wordEnd, spec), true
	case erabasic.RegisteredSortChara:
		return p.syntaxRegisteredSortChara(i, head, base, wordEnd, spec), true
	case erabasic.RegisteredHTMLTagSplit:
		return p.syntaxRegisteredHTMLTagSplit(i, head, base, wordEnd, spec), true
	case erabasic.RegisteredVariable:
		return p.syntaxRegisteredVariable(i, head, base, wordEnd), true
	case erabasic.RegisteredDTColumnOptions:
		return p.syntaxRegisteredDTColumnOptions(i, head, base, wordEnd), true
	case erabasic.RegisteredFormAny:
		return p.syntaxRegisteredFormAny(i, head, base, wordEnd), true
	case erabasic.RegisteredBit:
		return p.syntaxBits(i, head, base, wordEnd), true
	case erabasic.RegisteredSetter:
		return p.syntaxSetters(i, head, base, wordEnd, command), true
	case erabasic.RegisteredFields, erabasic.RegisteredScalar, erabasic.RegisteredInput, erabasic.RegisteredTimedInput:
		if command == "SAVEVAR" {
			return p.syntaxSAVEVAR(i, head, base, wordEnd), true
		}
		return p.syntaxRegisteredNamedFields(i, head, base, wordEnd, command, spec), true
	default:
		return -1, true
	}
}

func (p *formatter) syntaxRegisteredVariable(i int, head []byte, base, wordEnd int) int {
	analysis := p.commandAnalysisContext()
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok || !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "VARSIZE requires an array identifier")
		}
		p.syntaxOpaque(i)
		return -1
	}
	codeEnd := erabasic.RegisteredCodeEnd(base, end, comment)
	if erabasic.CommandFieldHasDeferredMarker(p.Src[base+start : codeEnd]) {
		p.syntaxOpaque(i)
		return -1
	}
	if erabasic.CommandFieldHasMandatoryMarker(p.Src[base+start : codeEnd]) {
		p.syntaxOpaque(i)
		return -1
	}
	left := erabasic.TrimInputLeft(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
	right := erabasic.TrimInputRight(p.Src, left, codeEnd, p.AllowFullwidthSpace)
	session, offset := analysis.ExpressionSessionFor(left, right)
	prefixEnd, prefixOK := erabasic.LabelIdentifierEndWithSession(p.Src[left:right], 0, session)
	prefixEnd += left
	if !prefixOK {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, left, "VARSIZE requires a bare array identifier")
		}
		p.syntaxOpaque(i)
		return -1
	}
	tokens, err := session.LexRange(erabasic.ExpressionSourceOriginal, offset, offset+prefixEnd-left, left)
	if err != nil || len(tokens) != 1 || tokens[0].Kind != erabasic.ExprIdentifier {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, left, "VARSIZE requires a bare array identifier")
		}
		p.syntaxOpaque(i)
		return -1
	}
	info, known := erabasic.BuiltinVariableInfoForDialect(tokens, analysis.Dialect)
	if p.expressionParseEnabled() {
		if known && (info.Rank == 0 || string(tokens[0].Text) == "RAND") {
			p.syntaxProblem(i, left, "VARSIZE requires an array identifier")
			p.syntaxOpaque(i)
			return -1
		}
	}
	if prefixEnd != right {
		if known && info.Rank > 0 && string(tokens[0].Text) != "RAND" && p.expressionParseEnabled() {
			p.ignoredCommandArguments(i, codeEnd, "VARSIZE")
		}
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
	p.setCodeEnd(i, right)
	return right
}

func (p *formatter) syntaxRegisteredDTColumnOptions(i int, head []byte, base, wordEnd int) int {
	analysis := p.commandAnalysisContext()
	mark := len(p.edits)
	fail := func(offset int, message string) int {
		p.truncateEdits(mark)
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, offset, message)
		}
		p.syntaxOpaque(i)
		return -1
	}
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok || !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		return fail(base+wordEnd, "DT_COLUMN_OPTIONS requires arguments")
	}
	codeEnd := erabasic.RegisteredCodeEnd(base, end, comment)
	parts := analysis.SplitTopLevel(p.Src, base+start, codeEnd, ',')
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		left := erabasic.TrimInputLeft(p.Src, last.Start, last.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, last.End, p.AllowFullwidthSpace)
		if left == right {
			parts = parts[:len(parts)-1]
		}
	}
	if len(parts) < 4 || (len(parts)-2)%2 != 0 {
		return fail(base+start, "DT_COLUMN_OPTIONS requires column options")
	}
	for n, field := range parts {
		left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
		if left == right {
			return fail(field.Start, "empty DT_COLUMN_OPTIONS argument")
		}
		if n >= 2 && n%2 == 0 {
			if !bytes.EqualFold(p.Src[left:right], []byte("DEFAULT")) {
				return fail(left, "DT_COLUMN_OPTIONS has an unknown option")
			}
			continue
		}
		if p.expressionParseEnabled() && !p.syntaxExpression(i, left, right, false) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
	}
	p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	codeEnd = erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
	p.setCodeEnd(i, codeEnd)
	return codeEnd
}

func (p *formatter) syntaxRegisteredNoArg(i int, head []byte, base, wordEnd int) int {
	if wordEnd >= len(head) {
		p.setCodeEnd(i, base+wordEnd)
		return base + wordEnd
	}
	if head[wordEnd] == ';' {
		p.syntaxOpaque(i)
		return -1
	}
	if !p.inputSpaceIn(head, wordEnd) {
		p.syntaxOpaque(i)
		return -1
	}
	tail := wordEnd + erabasic.InputSpaceSize(head, wordEnd, p.AllowFullwidthSpace)
	for tail < len(head) {
		size := erabasic.InputSpaceSize(head, tail, p.AllowFullwidthSpace)
		if size == 0 {
			break
		}
		tail += size
	}
	if tail < len(head) && head[tail] != ';' {
		p.syntaxOpaque(i)
		return -1
	}
	p.setCodeEnd(i, base+wordEnd)
	return base + wordEnd
}

func (p *formatter) syntaxRegisteredCommaGap(i, comma, end, leftBound int) {
	if !p.rules[CommaSpacing] {
		return
	}
	left := erabasic.TrimInputRight(p.Src, leftBound, comma, p.AllowFullwidthSpace)
	right := erabasic.TrimInputLeft(p.Src, comma+1, end, p.AllowFullwidthSpace)
	if erabasic.MandatoryInlineMarker(p.Src[:left], left-3) {
		left = comma
	}
	if erabasic.MandatoryInlineMarker(p.Src, right) {
		p.addEdit(i, left, comma, nil, CommaSpacing)
		return
	}
	if right < end && p.Src[right] != ',' && p.Src[right] != ')' && p.Src[right] != ']' {
		p.addEdit(i, left, right, []byte{',', ' '}, CommaSpacing)
	} else if left < comma {
		p.addEdit(i, left, comma, nil, CommaSpacing)
	}
}

func (p *formatter) syntaxRegisteredCommandGap(i int, head []byte, base, wordEnd, start, end int) {
	if !p.rules[CommandSpacing] {
		return
	}
	first := erabasic.TrimInputLeft(head, start, end, p.AllowFullwidthSpace)
	if first < end && head[first] != ';' && head[first] != ',' {
		p.addEdit(i, base+wordEnd, base+first, []byte{' '}, CommandSpacing)
	}
}

func (p *formatter) syntaxRegisteredCommaGaps(i int, parts []erabasic.SyntaxSpan, end int) {
	for n := 0; n+1 < len(parts); n++ {
		comma := parts[n].End
		for comma < parts[n+1].Start && p.Src[comma] != ',' {
			comma++
		}
		if comma >= parts[n+1].Start || p.Src[comma] != ',' {
			continue
		}
		leftBound := parts[n].Start
		fieldLeft := erabasic.TrimInputLeft(p.Src, parts[n].Start, parts[n].End, p.AllowFullwidthSpace)
		fieldRight := erabasic.TrimInputRight(p.Src, fieldLeft, parts[n].End, p.AllowFullwidthSpace)
		if fieldLeft >= fieldRight {
			leftBound = comma
		}
		p.syntaxRegisteredCommaGap(i, comma, end, leftBound)
	}
}

func (p *formatter) ignoredCommandArguments(i, offset int, command string) {
	p.warning(i, offset, "ignored_arguments", command+" has runtime-ignored arguments")
}
