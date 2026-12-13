package format

import "github.com/prepaser/erafmt/internal/erabasic"

func (p *formatter) syntaxRegisteredArraySort(i int, head []byte, base, wordEnd int, spec erabasic.RegisteredSpec) int {
	analysis := p.commandAnalysisContext()
	mark := len(p.edits)
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok {
		p.syntaxOpaque(i)
		return -1
	}
	if !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		if spec.Min == 0 {
			p.setCodeEnd(i, base+wordEnd)
			return base + wordEnd
		}
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "missing command argument")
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
	if len(parts) > 1 {
		first := parts[0]
		firstLeft := erabasic.TrimInputLeft(p.Src, first.Start, first.End, p.AllowFullwidthSpace)
		firstRight := erabasic.TrimInputRight(p.Src, firstLeft, first.End, p.AllowFullwidthSpace)
		second := parts[1]
		left := erabasic.TrimInputLeft(p.Src, second.Start, second.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, second.End, p.AllowFullwidthSpace)
		if !analysis.CommandFieldMayExpand(firstLeft, firstRight) && !analysis.CommandFieldMayExpand(left, right) && !analysis.CommandFieldKeyword(left, right, "FORWARD") && !analysis.CommandFieldKeyword(left, right, "BACK") {
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "array sort range requires FORWARD or BACK")
			}
			p.syntaxOpaque(i)
			return -1
		}
	}
	macroPrefix := false
	directionKeyword := false
	for n, field := range parts {
		left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
		if left == right {
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, field.Start, "empty command argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		fieldMayExpand := analysis.CommandFieldMayExpand(left, right)
		if n == 1 {
			keyword := analysis.CommandFieldKeyword(left, right, "FORWARD") || analysis.CommandFieldKeyword(left, right, "BACK")
			if !keyword && !fieldMayExpand {
				p.truncateEdits(mark)
				p.syntaxOpaque(i)
				return -1
			}
			directionKeyword = keyword && !macroPrefix
			macroPrefix = macroPrefix || fieldMayExpand
			continue
		}
		if n == 0 && !commandFieldVariableArgument(p, left, right) {
			if fieldMayExpand {
				p.truncateEdits(mark)
				p.syntaxOpaque(i)
				return -1
			}
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "invalid array variable argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		if n == 0 && !fieldMayExpand {
			if tokens, err := analysis.CommandFieldTokens(left, right); err == nil {
				if erabasic.BuiltinVariableReadOnly(tokens, analysis.Dialect) {
					p.truncateEdits(mark)
					p.syntaxProblem(i, left, "ARRAYSORT requires a mutable array variable")
					p.syntaxOpaque(i)
					return -1
				}
				if info, known := erabasic.BuiltinVariableRoleInfo(tokens, analysis.Dialect); known && info.Rank != 1 {
					p.truncateEdits(mark)
					p.syntaxProblem(i, left, "invalid array variable argument")
					p.syntaxOpaque(i)
					return -1
				}
			}
		}
		if n >= 2 && !analysis.CommandRawTypeValid(erabasic.KnownValueNumeric, left, right) {
			p.truncateEdits(mark)
			if directionKeyword && !fieldMayExpand {
				if tokens, err := analysis.CommandFieldTokens(left, right); err == nil && erabasic.BuiltinScalarIndexesMissing(tokens, analysis.Dialect) {
					p.syntaxProblem(i, left, "scalar variable requires indexes")
					p.syntaxOpaque(i)
					return -1
				}
			}
			if macroPrefix || fieldMayExpand {
				p.syntaxOpaque(i)
				return -1
			}
			p.syntaxProblem(i, left, "invalid ARRAYSORT argument type")
			p.syntaxOpaque(i)
			return -1
		}
		macroPrefix = macroPrefix || fieldMayExpand
		if macroPrefix && n >= 2 {
			tokens, err := analysis.LexSyntaxRange(left, right)
			if err == nil && erabasic.ConstantExpressionsValid(tokens) != nil {
				p.truncateEdits(mark)
				p.syntaxOpaque(i)
				return -1
			}
		}
		if !p.syntaxExpression(i, left, right, false) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
	}
	if overflow && p.expressionParseEnabled() {
		p.ignoredCommandArguments(i, codeEnd, "ARRAYSORT")
		p.truncateEdits(mark)
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	p.setCodeEnd(i, erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace))
	return erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
}

func (p *formatter) syntaxRegisteredSortChara(i int, head []byte, base, wordEnd int, spec erabasic.RegisteredSpec) int {
	analysis := p.commandAnalysisContext()
	mark := len(p.edits)
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok {
		p.syntaxOpaque(i)
		return -1
	}
	if !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		p.setCodeEnd(i, base+wordEnd)
		return base + wordEnd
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
	macroPrefix := false
	for n, field := range parts {
		left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
		if left == right {
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, field.Start, "empty command argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		fieldMayExpand := analysis.CommandFieldMayExpand(left, right)
		if (n == len(parts)-1 || len(parts) == 1) && (analysis.CommandFieldKeyword(left, right, "FORWARD") || analysis.CommandFieldKeyword(left, right, "BACK")) {
			continue
		}
		if len(parts) == 2 && n == 1 && !analysis.CommandFieldKeyword(left, right, "FORWARD") && !analysis.CommandFieldKeyword(left, right, "BACK") && !fieldMayExpand {
			p.truncateEdits(mark)
			if macroPrefix {
				p.syntaxOpaque(i)
				return -1
			}
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "SORTCHARA requires FORWARD or BACK")
			}
			p.syntaxOpaque(i)
			return -1
		}
		if n == 0 && (len(parts) == 1 || len(parts) == 2) && !analysis.CommandFieldVariableArgument(left, right) {
			p.truncateEdits(mark)
			if fieldMayExpand {
				p.syntaxOpaque(i)
				return -1
			}
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "invalid SORTCHARA variable argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		if n == 0 {
			if tokens, err := analysis.CommandFieldTokens(left, right); err == nil && !erabasic.CommandMacroPossibleForDialect(tokens, analysis.Dialect) {
				if erabasic.BuiltinVariableReadOnly(tokens, analysis.Dialect) {
					p.truncateEdits(mark)
					p.syntaxProblem(i, left, "SORTCHARA requires a mutable character variable")
					p.syntaxOpaque(i)
					return -1
				}
				if info, known := erabasic.BuiltinVariableRoleInfo(tokens, analysis.Dialect); known && !info.Character {
					p.truncateEdits(mark)
					p.syntaxProblem(i, left, "invalid SORTCHARA argument type")
					p.syntaxOpaque(i)
					return -1
				}
			}
		}
		rawRoles := erabasic.CommandRoles{}
		if !analysis.CommandFieldTypeValid("SORTCHARA", n, left, right, &rawRoles) {
			p.truncateEdits(mark)
			if macroPrefix || fieldMayExpand {
				p.syntaxOpaque(i)
				return -1
			}
			p.syntaxProblem(i, left, "invalid SORTCHARA argument type")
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
		p.ignoredCommandArguments(i, codeEnd, "SORTCHARA")
		p.truncateEdits(mark)
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	p.setCodeEnd(i, erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace))
	return erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
}
