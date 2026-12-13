package erabasic

import "strings"

type MethodReferenceRole uint8

const (
	methodReferenceAny MethodReferenceRole = iota
	methodReferenceOneDimensional
	methodReferenceArray
	methodReferenceNumericArray
	methodReferenceNumericOneDimensional
	methodReferenceCharacter
	methodReferenceCharacterNumeric
	methodReferenceCharacterNumericOneDimensional
	methodReferenceMutableArray
	methodReferenceMutableOneDimensional
	methodReferenceMutableNumericScalar
	methodReferenceMutableNumericOneDimensional
	methodReferenceMutableStringOneDimensional
	methodReferenceMutableString
)

func (p *SemanticContext) MethodReferenceInfo(tokens []ExprToken) (BuiltinVariable, bool) {
	tokens = stripExpressionParens(tokens)
	if len(tokens) > 0 && tokens[0].Kind == ExprOperator && string(tokens[0].Text) == "+" {
		tokens = stripExpressionParens(tokens[1:])
	}
	if !VariableArgumentTokens(tokens) || len(tokens) == 0 || tokens[0].Kind != ExprIdentifier {
		return BuiltinVariable{}, false
	}
	if len(tokens) > 1 && string(tokens[1].Text) == "@" {
		return BuiltinVariable{}, false
	}
	name := string(tokens[0].Text)
	if ReservedBuiltinMethod(name) {
		return BuiltinVariable{}, false
	}
	info, known := BuiltinVariableInfoByName(name, p.Dialect)
	if !known {
		return BuiltinVariable{}, false
	}
	return info, true
}

func (p *SemanticContext) MethodReferenceRoleValid(field SyntaxSpan, role MethodReferenceRole, required bool) (int, string, bool) {
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		if required {
			return left, "method contains an omitted argument", false
		}
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return 0, "", true
	}
	if _, valid, proven := indexedBuiltinType(stripExpressionParens(tokens), p.Dialect); proven && !valid {
		return left, "method argument has an incompatible type", false
	}
	if role == methodReferenceMutableNumericScalar && BuiltinScalarIndexesMissing(tokens, p.Dialect) {
		return left, "scalar variable requires indexes", false
	}
	info, known := p.MethodReferenceInfo(tokens)
	if !known {
		trimmed := stripExpressionParens(tokens)
		if len(trimmed) > 0 && trimmed[0].Kind == ExprIdentifier && (len(trimmed) < 2 || string(trimmed[1].Text) != "@") {
			if _, builtin := BuiltinVariableInfoByName(string(trimmed[0].Text), p.Dialect); builtin && !VariableArgumentTokens(tokens) {
				return left, "method argument has an incompatible type", false
			}
		}
		if KnownExpressionTypeForDialect(tokens, p.Dialect) != KnownValueUnknown {
			return left, "method argument has an incompatible type", false
		}
		return 0, "", true
	}
	valid := true
	switch role {
	case methodReferenceOneDimensional:
		valid = info.Rank == 1
	case methodReferenceArray:
		valid = info.Rank >= 1
	case methodReferenceNumericArray:
		valid = info.Value == KnownValueNumeric && info.Rank >= 1
	case methodReferenceNumericOneDimensional:
		valid = info.Value == KnownValueNumeric && info.Rank == 1
	case methodReferenceCharacter:
		valid = info.Character
	case methodReferenceCharacterNumeric:
		valid = info.Character && info.Value == KnownValueNumeric
	case methodReferenceCharacterNumericOneDimensional:
		valid = info.Character && info.Value == KnownValueNumeric && info.Rank == 1
	case methodReferenceMutableArray:
		valid = !info.Character && !info.ReadOnly && info.Rank >= 1
	case methodReferenceMutableOneDimensional:
		valid = !info.Character && !info.ReadOnly && info.Rank == 1
	case methodReferenceMutableNumericScalar:
		valid = info.Value == KnownValueNumeric && !info.ReadOnly
	case methodReferenceMutableNumericOneDimensional:
		valid = !info.Character && info.Value == KnownValueNumeric && !info.ReadOnly && info.Rank == 1
	case methodReferenceMutableStringOneDimensional:
		valid = !info.Character && info.Value == KnownValueString && !info.ReadOnly && info.Rank == 1
	case methodReferenceMutableString:
		valid = info.Value == KnownValueString && !info.ReadOnly
	}
	if !valid {
		return left, "method argument has an incompatible type", false
	}
	return 0, "", true
}

func (p *SemanticContext) MethodReferenceSameTypeValid(field SyntaxSpan, want KnownValueType, required bool) (int, string, bool) {
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		if required {
			return left, "method contains an omitted argument", false
		}
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return 0, "", true
	}
	if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
		return left, "scalar variable requires indexes", false
	}
	actual := KnownExpressionTypeForDialect(tokens, p.Dialect)
	if want != KnownValueUnknown && actual != KnownValueUnknown && actual != want {
		return left, "method argument has an incompatible type", false
	}
	return 0, "", true
}

func (p *SemanticContext) RandArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 1 || len(parts) > 2 {
		return start, "method argument count does not match", false
	}
	if len(parts) == 2 {
		if left, right := ExtraFieldBoundsWithSpace(p.Src, parts[0], p.AllowFullwidthSpace); left == right {
			secondLeft, secondRight := ExtraFieldBoundsWithSpace(p.Src, parts[1], p.AllowFullwidthSpace)
			if secondLeft != secondRight {
				if tokens, err := p.LexSyntaxRange(secondLeft, secondRight); err == nil && bareRandReference(tokens) {
					return secondLeft, "method argument has an incompatible type", false
				}
			}
			return p.MethodFieldTypeValid(parts[1], KnownValueNumeric, true)
		}
	}
	for _, field := range parts {
		left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
		if left != right {
			tokens, err := p.LexSyntaxRange(left, right)
			if err == nil && bareRandReference(tokens) {
				return left, "method argument has an incompatible type", false
			}
		}
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func bareRandReference(tokens []ExprToken) bool {
	return len(tokens) > 0 && tokens[0].Kind == ExprIdentifier && string(tokens[0].Text) == "RAND" && (len(tokens) == 1 || string(tokens[1].Text) != "(")
}

func (p *SemanticContext) GetNumArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	maximum := 2
	if p.Dialect == EMEE {
		maximum = 3
	}
	if len(parts) < 2 || len(parts) > maximum {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], methodReferenceAny, true); !valid {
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

func (p *SemanticContext) FindElementArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	return p.MethodReferenceSameTypeNumericTailValid(parts, start, 5, methodReferenceOneDimensional)
}

func (p *SemanticContext) MethodReferenceValueType(field SyntaxSpan) KnownValueType {
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		return KnownValueUnknown
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return KnownValueUnknown
	}
	if info, known := p.MethodReferenceInfo(tokens); known {
		return info.Value
	}
	return KnownExpressionTypeForDialect(tokens, p.Dialect)
}

func (p *SemanticContext) ArrayMultiSortArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 {
		return start, "method argument count does not match", false
	}
	for n, field := range parts {
		role := methodReferenceMutableArray
		if n == 0 {
			role = methodReferenceMutableOneDimensional
		} else if offset, message, valid := p.EmueraArrayMultiSortSecondaryValid(field); !valid {
			return offset, message, false
		}
		if offset, message, valid := p.MethodReferenceRoleValid(field, role, true); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) EmueraArrayMultiSortSecondaryValid(field SyntaxSpan) (int, string, bool) {
	if p.Dialect != Emuera1824 {
		return 0, "", true
	}
	left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
	if left == right {
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return 0, "", true
	}
	info, known := BuiltinVariableRoleInfo(tokens, p.Dialect)
	if known && info.Rank == 3 {
		return left, "method argument has an incompatible type", false
	}
	return 0, "", true
}

func (p *SemanticContext) SumArrayArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	role := methodReferenceNumericArray
	if command == "SUMCARRAY" {
		role = methodReferenceCharacterNumeric
	}
	return p.MethodReferenceNumericTailValid(parts, start, role)
}

func (p *SemanticContext) ArrayExtremaArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	role := methodReferenceNumericOneDimensional
	if strings.HasSuffix(command, "CARRAY") {
		role = methodReferenceCharacterNumericOneDimensional
	}
	return p.MethodReferenceNumericTailValid(parts, start, role)
}

func (p *SemanticContext) MatchArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	role := methodReferenceOneDimensional
	if command == "CMATCH" {
		role = methodReferenceCharacter
	}
	return p.MethodReferenceSameTypeNumericTailValid(parts, start, 4, role)
}

func (p *SemanticContext) MethodReferenceNumericTailValid(parts []SyntaxSpan, start int, role MethodReferenceRole) (int, string, bool) {
	if len(parts) < 1 || len(parts) > 3 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], role, true); !valid {
		return offset, message, false
	}
	for _, field := range parts[1:] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, false); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) MethodReferenceSameTypeNumericTailValid(parts []SyntaxSpan, start, maximum int, role MethodReferenceRole) (int, string, bool) {
	if len(parts) < 2 || len(parts) > maximum {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], role, true); !valid {
		return offset, message, false
	}
	if offset, message, valid := p.MethodReferenceSameTypeValid(parts[1], p.MethodReferenceValueType(parts[0]), true); !valid {
		return offset, message, false
	}
	for _, field := range parts[2:] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, false); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) InRangeArrayArgumentsValid(command string, parts []SyntaxSpan, start int) (int, string, bool) {
	maximum := 5
	if p.Dialect == Emuera1824 {
		maximum = 6
	}
	if len(parts) < 3 || len(parts) > maximum {
		return start, "method argument count does not match", false
	}
	role := methodReferenceNumericOneDimensional
	if command == "INRANGECARRAY" {
		role = methodReferenceCharacterNumeric
		if p.Dialect == EMEE {
			role = methodReferenceCharacterNumericOneDimensional
		}
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], role, true); !valid {
		return offset, message, false
	}
	for n, field := range parts[1:] {
		if p.Dialect == Emuera1824 && n >= 4 {
			continue
		}
		required := n < 2
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, required); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) StrJoinArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 1 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], methodReferenceArray, true); !valid {
		return offset, message, false
	}
	if offset, message, valid := p.StrJoinCharacterRangeValid(parts); !valid {
		return offset, message, false
	}
	if len(parts) > 1 {
		if offset, message, valid := p.MethodFieldTypeValid(parts[1], KnownValueString, false); !valid {
			return offset, message, false
		}
	}
	if len(parts) > 2 {
		for _, field := range parts[2:] {
			if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, false); !valid {
				return offset, message, false
			}
		}
	}
	return 0, "", true
}

func (p *SemanticContext) StrJoinCharacterRangeValid(parts []SyntaxSpan) (int, string, bool) {
	left, right := ExtraFieldBoundsWithSpace(p.Src, parts[0], p.AllowFullwidthSpace)
	if left == right {
		return 0, "", true
	}
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
		return 0, "", true
	}
	normalized := stripExpressionParens(tokens)
	if len(normalized) > 0 && normalized[0].Kind == ExprOperator && string(normalized[0].Text) == "+" {
		normalized = stripExpressionParens(normalized[1:])
	}
	info, known := p.MethodReferenceInfo(normalized)
	if !known || !info.Character {
		return 0, "", true
	}
	if len(normalized) > 1 && string(normalized[1].Text) == ":" {
		if _, proven := BuiltinVariableRoleInfo(normalized, p.Dialect); !proven {
			return 0, "", true
		}
	}
	if info.Value == KnownValueString {
		return left, "method argument has an incompatible type", false
	}
	if len(parts) < 4 {
		return 0, "", true
	}
	lengthLeft, lengthRight := ExtraFieldBoundsWithSpace(p.Src, parts[3], p.AllowFullwidthSpace)
	if lengthLeft == lengthRight {
		return 0, "", true
	}
	lengthTokens, err := p.LexSyntaxRange(lengthLeft, lengthRight)
	if err != nil || ExpressionNeedsDeferral(lengthTokens, p.Dialect) {
		return 0, "", true
	}
	length, known := constantIntegerValue(lengthTokens)
	if !known || length <= 0 {
		return 0, "", true
	}
	return left, "method argument has an incompatible type", false
}
