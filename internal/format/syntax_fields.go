package format

import (
	"bytes"

	"github.com/prepaser/erafmt/internal/erabasic"
)

func (p *formatter) syntaxRegisteredNamedFields(i int, head []byte, base, wordEnd int, command string, spec erabasic.RegisteredSpec) int {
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
	arg := base + start
	p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
	codeEnd := base + comment
	if comment < 0 {
		codeEnd = base + end
	}
	if erabasic.CommandFieldHasDeferredMarker(p.Src[base+start : codeEnd]) {
		p.syntaxOpaque(i)
		return -1
	}
	parts := analysis.SplitTopLevel(p.Src, arg, codeEnd, ',')
	if !p.expressionParseEnabled() {
		p.setCodeEnd(i, erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace))
		return erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
	}
	max := int(spec.Max)
	if p.Dialect == erabasic.Emuera1824 {
		switch spec.Mode {
		case erabasic.RegisteredInput:
			max = 1
		case erabasic.RegisteredTimedInput:
			max = 4
		}
	}
	if command == "HTML_PRINT" && p.Dialect == erabasic.Emuera1824 {
		max = 1
	}
	allowTrailing := spec.Mode == erabasic.RegisteredFields || spec.Mode == erabasic.RegisteredTimedInput
	if spec.Unbounded {
		max = len(parts)
	}
	parts, overflow := erabasic.CommandPrefixParts(p.Src, parts, max, int(spec.Min), p.AllowFullwidthSpace, allowTrailing)
	if spec.Mode == erabasic.RegisteredScalar && len(parts) < 1 && spec.Min > 0 {
		p.syntaxProblem(i, arg, "expected one command argument")
		p.syntaxOpaque(i)
		return -1
	}
	if command == "SETCOLOR" || command == "SETBGCOLOR" {
		if len(parts) != 1 && len(parts) != 3 {
			if len(parts) < 3 && analysis.CommandFieldsMayExpand(parts) {
				p.truncateEdits(mark)
				p.syntaxOpaque(i)
				return -1
			}
			p.syntaxProblem(i, arg, "expected one or three command arguments")
			p.syntaxOpaque(i)
			return -1
		}
	}
	if len(parts) < int(spec.Min) {
		if analysis.CommandFieldsMayExpand(parts) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
		p.syntaxProblem(i, arg, "too few command arguments")
		p.syntaxOpaque(i)
		return -1
	}
	roles := erabasic.CommandRoles{}
	saveCharaIDs := make(map[int64]struct{})
	for n, field := range parts {
		left := erabasic.TrimInputLeft(p.Src, field.Start, field.End, p.AllowFullwidthSpace)
		right := erabasic.TrimInputRight(p.Src, left, field.End, p.AllowFullwidthSpace)
		if left == right {
			if spec.Mode != erabasic.RegisteredInput {
				p.truncateEdits(mark)
				if p.expressionParseEnabled() {
					p.syntaxProblem(i, field.Start, "empty command argument")
				}
				p.syntaxOpaque(i)
				return -1
			}
			continue
		}
		if !analysis.CommandFieldTypeValid(command, n, left, right, &roles) {
			p.truncateEdits(mark)
			p.syntaxProblem(i, left, "command argument has an incompatible type")
			p.syntaxOpaque(i)
			return -1
		}
		if (command == "SETCOLOR" || command == "SETBGCOLOR") && analysis.CommandFieldHasUnpairedTernaryHashAt(left, right) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
		if command == "SAVECHARA" && n >= 2 && !roles.Macro {
			if tokens, err := analysis.CommandFieldTokens(left, right); err == nil && !erabasic.CommandMacroPossibleForDialect(tokens, analysis.Dialect) {
				if value, kind := erabasic.DirectIntegerLiteral(tokens); kind == erabasic.KnownValueNumeric {
					if value < 0 || value > 2147483647 {
						p.truncateEdits(mark)
						p.syntaxProblem(i, left, "SAVECHARA character ID is outside 0..2147483647")
						p.syntaxOpaque(i)
						return -1
					}
					if _, duplicate := saveCharaIDs[value]; duplicate {
						p.truncateEdits(mark)
						p.syntaxProblem(i, left, "SAVECHARA contains a duplicate character ID")
						p.syntaxOpaque(i)
						return -1
					}
					saveCharaIDs[value] = struct{}{}
				}
			}
		}
		fieldValid := analysis.RegisteredFieldValid(command, n, left, right)
		if n == 0 && erabasic.CommandFieldHasMandatoryMarker(p.Src[left:right]) && (command == "ARRAYSHIFT" || command == "ARRAYREMOVE") {
			fieldValid = analysis.CommandFieldVariableArgument(left, right)
			if command == "ARRAYSHIFT" {
				if tokens, err := analysis.CommandFieldTokens(left, right); err == nil {
					if info, known := erabasic.BuiltinVariableRoleInfo(tokens, analysis.Dialect); known && info.Rank != 1 {
						fieldValid = false
					}
				}
			}
		}
		if !fieldValid {
			p.truncateEdits(mark)
			if p.expressionParseEnabled() {
				p.syntaxProblem(i, left, "invalid command variable argument")
			}
			p.syntaxOpaque(i)
			return -1
		}
		valid := false
		if command == "PRINTFORMSN" && n == 0 {
			valid = p.syntaxPrintFormsLiteral(i, left, right)
		} else {
			valid = p.syntaxOrdinaryExpression(i, left, right, false)
		}
		if !valid {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
	}
	if overflow && p.expressionParseEnabled() {
		p.ignoredCommandArguments(i, codeEnd, command)
		p.truncateEdits(mark)
		p.syntaxOpaque(i)
		return -1
	}
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	codeEnd = erabasic.TrimInputRight(p.Src, base+start, codeEnd, p.AllowFullwidthSpace)
	p.setCodeEnd(i, codeEnd)
	return codeEnd
}

func (p *formatter) syntaxSAVEVAR(i int, head []byte, base, wordEnd int) int {
	analysis := p.commandAnalysisContext()
	start, end, comment, ok := analysis.RegisteredBody(head, wordEnd)
	if !ok {
		p.syntaxOpaque(i)
		return -1
	}
	if !erabasic.RegisteredHasArgumentWithSpace(head, start, end, p.AllowFullwidthSpace) {
		if p.expressionParseEnabled() {
			p.syntaxProblem(i, base+wordEnd, "SAVEVAR requires arguments")
		}
		p.syntaxOpaque(i)
		return -1
	}
	codeEnd := erabasic.RegisteredCodeEnd(base, end, comment)
	if erabasic.CommandFieldHasDeferredMarker(p.Src[base+start : codeEnd]) {
		p.syntaxOpaque(i)
		return -1
	}
	arg := base + start
	if bytes.Contains(p.Src[arg:codeEnd], []byte("[[")) {
		p.syntaxOpaque(i)
		return -1
	}
	parts := analysis.SplitTopLevel(p.Src, arg, codeEnd, ',')
	fields := parts
	if len(fields) > 1 {
		last := fields[len(fields)-1]
		if p.trimInputLeft(last.Start, last.End) >= p.trimInputRight(last.Start, last.End) {
			fields = fields[:len(fields)-1]
		}
	}
	if !p.expressionParseEnabled() {
		p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
		codeEnd = erabasic.TrimInputRight(p.Src, arg, codeEnd, p.AllowFullwidthSpace)
		p.setCodeEnd(i, codeEnd)
		return codeEnd
	}
	mark := len(p.edits)
	fail := func(offset int, message string) int {
		p.truncateEdits(mark)
		p.syntaxProblem(i, offset, message)
		p.syntaxOpaque(i)
		return -1
	}
	macroPrefix := false
	saveVarIDs := make(map[string]struct{})
	for n, field := range fields {
		left := p.trimInputLeft(field.Start, field.End)
		right := p.trimInputRight(left, field.End)
		if left == right {
			return fail(field.Start, "empty SAVEVAR argument")
		}
		tokens, err := analysis.LexSyntaxRange(left, right)
		if err != nil {
			p.truncateEdits(mark)
			p.expressionProblem(i, 0, err)
			p.syntaxOpaque(i)
			return -1
		}
		tokens = erabasic.StripCommandMarkers(tokens)
		potentialMacro := erabasic.SetterMacroPossibleForDialect(tokens, analysis.Dialect)
		if !macroPrefix && !potentialMacro {
			if n < 2 {
				if erabasic.KnownExpressionTypeForDialect(tokens, analysis.Dialect) == erabasic.KnownValueNumeric {
					return fail(left, "SAVEVAR requires string arguments")
				}
			} else {
				if !erabasic.VariableArgumentTokens(tokens) {
					return fail(left, "SAVEVAR requires a variable argument")
				}
				if erabasic.SavevarBuiltinTargetForbidden(tokens, analysis.Dialect) {
					return fail(left, "SAVEVAR cannot save a local or calculated variable")
				}
				if erabasic.BuiltinVariableReadOnly(tokens, analysis.Dialect) {
					return fail(left, "SAVEVAR cannot save a read-only variable")
				}
				if name, exact := erabasic.VariableSystemName(tokens); exact {
					if info, known := erabasic.BuiltinVariableInfoByName(name, analysis.Dialect); known && info.Character {
						return fail(left, "SAVEVAR does not accept character variables")
					}
				}
				if info, known := erabasic.BuiltinVariableInfoForDialect(tokens, analysis.Dialect); known && info.Character {
					return fail(left, "SAVEVAR does not accept character variables")
				}
				if identity, proven := erabasic.BuiltinVariableIdentity(tokens, analysis.Dialect); proven {
					if _, duplicate := saveVarIDs[identity]; duplicate {
						return fail(left, "SAVEVAR contains a duplicate variable")
					}
					saveVarIDs[identity] = struct{}{}
				}
			}
		}
		if !p.syntaxExpression(i, left, right, false) {
			p.truncateEdits(mark)
			p.syntaxOpaque(i)
			return -1
		}
		macroPrefix = macroPrefix || potentialMacro
	}
	if len(fields) < 3 && !macroPrefix {
		return fail(arg, "SAVEVAR requires two string arguments and a variable")
	}
	p.syntaxRegisteredCommandGap(i, head, base, wordEnd, start, end)
	p.syntaxRegisteredCommaGaps(i, parts, codeEnd)
	codeEnd = erabasic.TrimInputRight(p.Src, arg, codeEnd, p.AllowFullwidthSpace)
	p.setCodeEnd(i, codeEnd)
	return codeEnd
}
