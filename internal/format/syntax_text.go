package format

import "github.com/prepaser/erafmt/internal/erabasic"

func (p *formatter) syntaxRegisteredFormAny(i int, head []byte, base, wordEnd int) int {
	start, end, ok := erabasic.RegisteredFormAnyBody(head, wordEnd, p.AllowFullwidthSpace)
	if !ok || start >= end {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "command requires a FORM argument")
		}
		p.syntaxOpaque(i)
		return -1
	}
	if p.rules[CommandSpacing] && head[wordEnd] != ';' {
		p.addEdit(i, base+wordEnd, base+start, []byte{' '}, CommandSpacing)
	}
	p.syntaxReturnForm(i, base+start, base+end)
	return -1
}

func (p *formatter) syntaxRegisteredForm(i int, head []byte, base, wordEnd int, spec erabasic.RegisteredSpec) int {
	if spec.Min > 0 && wordEnd+max(1, erabasic.InputSpaceSize(head, wordEnd, p.AllowFullwidthSpace)) >= len(head) {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "missing FORM argument")
		}
		p.syntaxOpaque(i)
		return -1
	}
	if wordEnd >= len(head) {
		return base + wordEnd
	}
	if !p.inputSpaceIn(head, wordEnd) && head[wordEnd] != ';' {
		p.syntaxOpaque(i)
		return -1
	}
	start := base + wordEnd + erabasic.InputSpaceSize(head, wordEnd, p.AllowFullwidthSpace)
	if start == base+wordEnd {
		start++
	}
	if !p.expressionRulesEnabled() {
		return -1
	}
	if !p.syntaxForm(i, start, base+len(head), erabasic.FormLine) {
		p.syntaxOpaque(i)
	}
	return -1
}

func (p *formatter) syntaxRegisteredPrintV(i int, head []byte, base, wordEnd int) int {
	if wordEnd >= len(head) {
		return -1
	}
	if !p.inputSpaceIn(head, wordEnd) {
		p.syntaxOpaque(i)
		return -1
	}
	start := wordEnd + erabasic.InputSpaceSize(head, wordEnd, p.AllowFullwidthSpace)
	arg := erabasic.TrimInputLeft(head, start, len(head), p.AllowFullwidthSpace)
	if p.rules[CommandSpacing] && arg < len(head) && head[arg] != ';' {
		p.addEdit(i, base+wordEnd, base+arg, []byte{' '}, CommandSpacing)
	}
	if arg >= len(head) || head[arg] == ';' {
		return -1
	}
	if p.expressionParseEnabled() && !p.syntaxPrintV(i, base+start, base+len(head)) {
		p.syntaxOpaque(i)
	}
	return -1
}

func (p *formatter) syntaxRegisteredInputS(i int, head []byte, base, wordEnd int) int {
	analysis := p.commandAnalysisContext()
	start, end, ok := erabasic.RegisteredRawBodyWithSpace(head, wordEnd, p.AllowFullwidthSpace)
	if !ok {
		p.syntaxOpaque(i)
		return -1
	}
	if wordEnd == len(head) {
		p.setCodeEnd(i, base+wordEnd)
		return base + wordEnd
	}
	if erabasic.CommandFieldHasDeferredMarker(head[start:end]) {
		p.syntaxOpaque(i)
		return -1
	}
	if p.Dialect == erabasic.EMEE {
		mark := len(p.edits)
		bodyStart := base + start
		session, offset := analysis.ExpressionSessionFor(bodyStart, base+end)
		formEnd, err := session.ScanFormAt(erabasic.ExpressionSourceOriginal, offset, offset+base+end-bodyStart, erabasic.FormComma)
		n := formEnd - offset
		if err != nil {
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.expressionProblem(i, bodyStart, err)
			}
			p.syntaxOpaque(i)
			return -1
		}
		firstEnd := bodyStart + n
		if p.expressionRulesEnabled() && !p.syntaxForm(i, bodyStart, firstEnd, erabasic.FormComma) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
		if firstEnd < base+end {
			if p.Src[firstEnd] != ',' {
				p.syntaxOpaque(i)
				return -1
			}
			parts := analysis.SplitTopLevel(p.Src, firstEnd+1, base+end, ',')
			parts, overflow := erabasic.CommandPrefixParts(p.Src, parts, 2, 0, p.AllowFullwidthSpace, true)
			for _, field := range parts {
				left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
				right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
				if left == right {
					continue
				}
				if erabasic.CommandFieldHasDeferredMarker(p.Src[left:right]) {
					p.truncateEdits(mark)
					p.syntaxOpaque(i)
					return -1
				}
				if !p.syntaxExpression(i, left, right, false) {
					p.truncateEdits(mark)
					p.syntaxOpaque(i)
					return -1
				}
			}
			if overflow {
				if p.expressionParseEnabled() {
					p.ignoredCommandArguments(i, base+end, "INPUTS")
				}
				p.truncateEdits(mark)
				p.syntaxOpaque(i)
				return -1
			}
			p.syntaxRegisteredCommaGap(i, firstEnd, base+end, firstEnd)
			p.syntaxRegisteredCommaGaps(i, parts, base+end)
		}
		return -1
	}
	if p.Dialect == erabasic.CommonDialect {
		bodyStart, bodyEnd := base+start, base+end
		session, offset := analysis.ExpressionSessionFor(bodyStart, bodyEnd)
		formEnd, err := session.ScanFormAt(erabasic.ExpressionSourceOriginal, offset, offset+bodyEnd-bodyStart, erabasic.FormComma)
		n := formEnd - offset
		if err == nil && n < bodyEnd-bodyStart && p.Src[bodyStart+n] == ',' {
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, base+start, "INPUTS comma-separated arguments require a runtime dialect")
			}
			p.syntaxOpaque(i)
			return -1
		}
	}
	if p.expressionRulesEnabled() && !p.syntaxForm(i, base+start, base+end, erabasic.FormLine) {
		p.syntaxOpaque(i)
	}
	return -1
}

func (p *formatter) syntaxRegisteredHTMLTagSplit(i int, head []byte, base, wordEnd int, spec erabasic.RegisteredSpec) int {
	analysis := p.commandAnalysisContext()
	mark := len(p.edits)
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok || !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "missing HTML_TAGSPLIT argument")
		}
		p.syntaxOpaque(i)
		return -1
	}
	codeEnd := erabasic.RegisteredCodeEnd(base, end, comment)
	if erabasic.CommandFieldHasDeferredMarker(p.Src[base+start : codeEnd]) {
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
	if !p.expressionParseEnabled() {
		codeEnd = erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
		p.setCodeEnd(i, codeEnd)
		return codeEnd
	}
	parts := analysis.SplitTopLevel(p.Src, base+start, codeEnd, ',')
	parts, overflow := erabasic.CommandPrefixParts(p.Src, parts, int(spec.Max), int(spec.Min), p.AllowFullwidthSpace, true)
	if len(parts) < int(spec.Min) {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+start, "HTML_TAGSPLIT expects one to three arguments")
		}
		p.syntaxOpaque(i)
		return -1
	}
	macroPrefix := false
	for n, field := range parts {
		left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
		if left == right {
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "invalid HTML_TAGSPLIT argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		fieldMayExpand := analysis.CommandFieldMayExpand(left, right)
		if n > 0 && !analysis.CommandFieldVariableArgument(left, right) {
			p.truncateEdits(mark)
			if macroPrefix || fieldMayExpand {
				p.syntaxOpaque(i)
				return -1
			}
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "invalid HTML_TAGSPLIT argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		rawRoles := erabasic.CommandRoles{}
		if !analysis.CommandFieldTypeValid("HTML_TAGSPLIT", n, left, right, &rawRoles) {
			p.truncateEdits(mark)
			if macroPrefix || fieldMayExpand {
				p.syntaxOpaque(i)
				return -1
			}
			p.syntaxProblem(i, left, "invalid HTML_TAGSPLIT argument type")
			p.syntaxOpaque(i)
			return -1
		}
		macroPrefix = macroPrefix || fieldMayExpand
		if !p.syntaxExpression(i, left, right, false) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
	}
	if overflow && p.expressionParseEnabled() {
		p.ignoredCommandArguments(i, codeEnd, "HTML_TAGSPLIT")
		p.truncateEdits(mark)
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	p.setCodeEnd(i, erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace))
	return erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
}
