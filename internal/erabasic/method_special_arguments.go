package erabasic

import "strings"

func (p *SemanticContext) DataTableRowAddArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) == 0 {
		return start, "method requires an argument", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) == 1 {
		return 0, "", true
	}
	if len(parts) == 4 {
		if offset, message, valid := p.MethodFieldTypeValid(parts[3], KnownValueNumeric, true); !valid {
			return offset, message, false
		}
		for n, field := range parts[1:3] {
			left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
			if left == right {
				return left, "method contains an omitted argument", false
			}
			tokens, err := p.LexSyntaxRange(left, right)
			if err != nil {
				return 0, "", true
			}
			expected := KnownValueUnknown
			if n == 0 {
				expected = KnownValueString
			}
			if known, valid := p.MethodReferenceFieldValid(tokens, expected, true); known && !valid {
				return left, "method argument has an incompatible type", false
			}
		}
		return 0, "", true
	}
	if (len(parts)-1)%2 != 0 {
		return start, "method argument count does not match", false
	}
	for n := 1; n < len(parts); n += 2 {
		if offset, message, valid := p.MethodFieldTypeValid(parts[n], KnownValueString, true); !valid {
			return offset, message, false
		}
		if offset, message, valid := p.MethodFieldTypeValid(parts[n+1], KnownValueUnknown, false); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) DataTableRowRemoveArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) != 2 && len(parts) != 3 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) == 2 {
		return p.MethodFieldTypeValid(parts[1], KnownValueNumeric, true)
	}
	if offset, message, valid := p.MethodReferenceArgumentValid(parts[1], KnownValueNumeric, true, true); !valid {
		return offset, message, false
	}
	return p.MethodFieldTypeValid(parts[2], KnownValueNumeric, true)
}

func (p *SemanticContext) DataTableToXMLArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) != 1 && len(parts) != 2 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) == 2 {
		return p.MethodReferenceArgumentValid(parts[1], KnownValueString, true, true)
	}
	return 0, "", true
}

func (p *SemanticContext) EnumFilesArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) == 0 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) > 1 {
		if offset, message, valid := p.MethodFieldTypeValid(parts[1], KnownValueString, true); !valid {
			return offset, message, false
		}
	}
	if len(parts) > 2 {
		if offset, message, valid := p.MethodFieldTypeValid(parts[2], KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	if len(parts) > 3 {
		return p.MethodReferenceArgumentValid(parts[3], KnownValueString, true, true)
	}
	return 0, "", true
}

func (p *SemanticContext) DynamicMethodArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) == 0 {
		return start, "method requires an argument", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) < 2 {
		return 0, "", true
	}
	want := KnownValueNumeric
	if command == "GETMETHS" {
		want = KnownValueString
	}
	return p.MethodFieldTypeValid(parts[1], want, false)
}

func (p *SemanticContext) RegexpMatchArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	for _, field := range parts[:2] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueString, true); !valid {
			return offset, message, false
		}
	}
	if len(parts) == 2 {
		return 0, "", true
	}
	if len(parts) == 3 {
		return p.MethodFieldTypeValid(parts[2], KnownValueNumeric, true)
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[2], methodReferenceMutableNumericScalar, true); !valid {
		return offset, message, false
	}
	return p.MethodReferenceRoleValid(parts[3], methodReferenceMutableStringOneDimensional, true)
}

func (p *SemanticContext) DataTableSelectArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 1 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueString, true); !valid {
		return offset, message, false
	}
	for _, field := range parts[1:min(len(parts), 3)] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueString, false); !valid {
			return offset, message, false
		}
	}
	if len(parts) == 4 {
		return p.MethodReferenceRoleValid(parts[3], methodReferenceMutableNumericOneDimensional, true)
	}
	return 0, "", true
}

func (p *SemanticContext) XmlGetArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueUnknown, true); !valid {
		return offset, message, false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[1], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) >= 3 {
		left, right := ExtraFieldBoundsWithSpace(p.Src, parts[2], p.AllowFullwidthSpace)
		if left == right {
			return left, "method contains an omitted argument", false
		}
		tokens, err := p.LexSyntaxRange(left, right)
		if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
			return 0, "", true
		}
		actual := KnownExpressionTypeForDialect(tokens, p.Dialect)
		if actual == KnownValueNumeric {
			if offset, message, valid := p.MethodFieldTypeValid(parts[2], KnownValueNumeric, true); !valid {
				return offset, message, false
			}
		} else if offset, message, valid := p.MethodReferenceRoleValid(parts[2], methodReferenceMutableStringOneDimensional, true); !valid {
			return offset, message, false
		}
	}
	if len(parts) == 4 {
		return p.MethodFieldTypeValid(parts[3], KnownValueNumeric, true)
	}
	return 0, "", true
}

func (p *SemanticContext) XmlTargetArgumentsValid(field SyntaxSpan, byName bool) (int, string, bool) {
	if byName {
		return p.MethodFieldTypeValid(field, KnownValueString, true)
	}
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		return left, "method contains an omitted argument", false
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return 0, "", true
	}
	if KnownExpressionTypeForDialect(tokens, p.Dialect) == KnownValueNumeric {
		return p.MethodFieldTypeValid(field, KnownValueNumeric, true)
	}
	return p.MethodReferenceRoleValid(field, methodReferenceMutableString, true)
}

func (p *SemanticContext) XmlAddNodeArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 3 || len(parts) > 5 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.XmlTargetArgumentsValid(parts[0], strings.HasSuffix(command, "_BYNAME")); !valid {
		return offset, message, false
	}
	for _, field := range parts[1:3] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueString, true); !valid {
			return offset, message, false
		}
	}
	for _, field := range parts[3:] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) XmlRemoveNodeArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 || len(parts) > 3 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.XmlTargetArgumentsValid(parts[0], strings.HasSuffix(command, "_BYNAME")); !valid {
		return offset, message, false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[1], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) == 3 {
		return p.MethodFieldTypeValid(parts[2], KnownValueNumeric, true)
	}
	return 0, "", true
}

func (p *SemanticContext) MethodFieldTypeValid(field SyntaxSpan, expected KnownValueType, required bool) (int, string, bool) {
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		if required {
			return left, "method contains an omitted argument", false
		}
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil {
		return 0, "", true
	}
	if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
		return left, "scalar variable requires indexes", false
	}
	actual := KnownExpressionTypeForDialect(tokens, p.Dialect)
	if actual != KnownValueUnknown && !CommandTypeMatches(expected, actual) {
		return left, "method argument has an incompatible type", false
	}
	return 0, "", true
}

func (p *SemanticContext) MethodReferenceArgumentValid(field SyntaxSpan, expected KnownValueType, required bool, requireArray bool) (int, string, bool) {
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		if required {
			return left, "method contains an omitted argument", false
		}
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil {
		return 0, "", true
	}
	if known, valid := p.MethodReferenceFieldValid(tokens, expected, requireArray); known && !valid {
		return left, "method argument has an incompatible type", false
	}
	return 0, "", true
}

func (p *SemanticContext) MethodReferenceFieldValid(tokens []ExprToken, expected KnownValueType, requireArray bool) (bool, bool) {
	tokens = stripExpressionParens(tokens)
	if info, known := BuiltinVariableRoleInfo(tokens, p.Dialect); known {
		if BuiltinVariableReadOnly(tokens, p.Dialect) {
			return true, false
		}
		return true, !info.Character && (!requireArray || info.Rank == 1) && (expected == KnownValueUnknown || info.Value == expected)
	}
	if KnownExpressionTypeForDialect(tokens, p.Dialect) != KnownValueUnknown {
		return true, false
	}
	return false, false
}

func (p *SemanticContext) ReplaceArgumentsValid(parts []SyntaxSpan) (int, string, bool) {
	mode, modeKnown := int64(0), false
	for n, field := range parts {
		left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
		if left == right {
			return left, "method contains an omitted argument", false
		}
		tokens, err := p.LexSyntaxRange(left, right)
		if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
			return 0, "", true
		}
		if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
			return left, "scalar variable requires indexes", false
		}
		expected := KnownValueNumeric
		if n < 3 {
			expected = KnownValueString
		}
		if !CommandTypeMatches(expected, KnownExpressionTypeForDialect(tokens, p.Dialect)) {
			return left, "method argument has an incompatible type", false
		}
		if n == 3 {
			mode, modeKnown = constantIntegerValue(tokens)
		}
	}
	if modeKnown && int32(mode) == 1 {
		return p.MethodReferenceRoleValid(parts[2], methodReferenceMutableStringOneDimensional, true)
	}
	return 0, "", true
}

func containsExpressionMarker(tokens []ExprToken) bool {
	for _, token := range tokens {
		if token.Kind == ExprMarker {
			return true
		}
	}
	return false
}

func containsExpressionForm(tokens []ExprToken) bool {
	for _, token := range tokens {
		if token.Kind == ExprForm {
			return true
		}
	}
	return false
}
