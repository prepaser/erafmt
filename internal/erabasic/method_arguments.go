package erabasic

func (p *SemanticContext) MethodSignature(command string) (MethodSignature, bool) {
	if p.Dialect == EMEE {
		if signature, ok := modernMethodSignatures[command]; ok {
			return signature, true
		}
	}
	if signature, ok := simpleMethodSignatures[command]; ok {
		return signature, true
	}
	return MethodSignature{}, false
}

func ExpressionNeedsDeferral(tokens []ExprToken, dialect Dialect) bool {
	return CommandMacroPossibleForDialect(tokens, dialect) || containsExpressionMarker(tokens) || containsExpressionForm(tokens)
}

func (p *SemanticContext) MethodArgumentParts(start, end int) ([]ExprToken, []SyntaxSpan, error) {
	tokens, err := p.LexSyntaxRange(start, end)
	if err != nil {
		return nil, nil, err
	}
	parts := p.SplitTopLevel(p.Src, start, end, ',')
	if len(parts) > 0 {
		left, right := ExtraFieldBoundsWithSpace(p.Src, parts[len(parts)-1], p.AllowFullwidthSpace)
		if left == right {
			parts = parts[:len(parts)-1]
		}
	}
	return tokens, parts, nil
}

func (p *SemanticContext) SimpleMethodArgumentsValid(command string, start, end int) (int, string, bool) {
	signature, registered := p.MethodSignature(command)
	if !registered || !p.expressionParseEnabled() {
		return 0, "", true
	}
	if signature.Matrix != methodMatrixNone {
		if TrimInputLeft(p.Src, start, end, p.AllowFullwidthSpace) == end {
			return start, "method argument count does not match", false
		}
		tokens, parts, err := p.MethodArgumentParts(start, end)
		if err != nil {
			return 0, "", true
		}
		if containsExpressionMarker(tokens) || containsExpressionForm(tokens) {
			return 0, "", true
		}
		if CommandMacroPossibleForDialect(tokens, p.Dialect) {
			return 0, "", true
		}
		return p.MethodMatrixArgumentsValid(signature.Matrix, signature.MatrixNullable, parts, start)
	}
	minimum, optional := signature.Minimum, signature.Minimum > 0 || signature.MinimumSet
	if !optional {
		minimum = len(signature.Arguments)
	}
	if TrimInputLeft(p.Src, start, end, p.AllowFullwidthSpace) == end {
		if signature.Variadic != KnownValueUnknown || signature.SameAsFirst {
			return start, "method requires an argument", false
		}
		if len(signature.Variants) != 0 {
			return p.MethodVariantsValid(signature.Variants, nil, start)
		}
		if signature.Validation != methodValidationNone && minimum > 0 {
			return start, "method requires an argument", false
		}
		if len(signature.Arguments) == 0 || minimum == 0 {
			return 0, "", true
		}
		return start, "method requires an argument", false
	}
	tokens, parts, err := p.MethodArgumentParts(start, end)
	if err != nil {
		return 0, "", true
	}
	if signature.Variadic != KnownValueUnknown || signature.SameAsFirst {
		return p.MethodVariadicValid(signature, parts, start)
	}
	if CommandMacroPossibleForDialect(tokens, p.Dialect) {
		return 0, "", true
	}
	for _, token := range tokens {
		if token.Kind == ExprMarker || token.Kind == ExprForm {
			return 0, "", true
		}
	}
	if signature.Validation != methodValidationNone {
		switch signature.Validation {
		case methodValidationDataTableRowAdd:
			return p.DataTableRowAddArgumentsValid(parts, start)
		case methodValidationDataTableRowRemove:
			return p.DataTableRowRemoveArgumentsValid(parts, start)
		case methodValidationDataTableToXML:
			return p.DataTableToXMLArgumentsValid(parts, start)
		case methodValidationEnumFiles:
			return p.EnumFilesArgumentsValid(parts, start)
		case methodValidationDynamicMethod:
			return p.DynamicMethodArgumentsValid(command, parts, start)
		case methodValidationRand:
			return p.RandArgumentsValid(parts, start)
		case methodValidationGetNum:
			return p.GetNumArgumentsValid(parts, start)
		case methodValidationFindElement:
			return p.FindElementArgumentsValid(parts, start)
		case methodValidationArrayMultiSort:
			return p.ArrayMultiSortArgumentsValid(parts, start)
		case methodValidationSumArray:
			return p.SumArrayArgumentsValid(command, parts, start)
		case methodValidationMatch:
			return p.MatchArgumentsValid(command, parts, start)
		case methodValidationInRangeArray:
			return p.InRangeArrayArgumentsValid(command, parts, start)
		case methodValidationStrJoin:
			return p.StrJoinArgumentsValid(parts, start)
		case methodValidationRegexpMatch:
			return p.RegexpMatchArgumentsValid(parts, start)
		case methodValidationGetBit:
			return p.GetBitArgumentsValid(parts, start)
		case methodValidationArrayExtrema:
			return p.ArrayExtremaArgumentsValid(command, parts, start)
		case methodValidationDataTableSelect:
			return p.DataTableSelectArgumentsValid(parts, start)
		case methodValidationXMLGet:
			return p.XmlGetArgumentsValid(parts, start)
		case methodValidationXMLAddNode:
			return p.XmlAddNodeArgumentsValid(command, parts, start)
		case methodValidationXMLRemoveNode:
			return p.XmlRemoveNodeArgumentsValid(command, parts, start)
		case methodValidationFindChara:
			return p.FindCharaArgumentsValid(parts, start)
		case methodValidationGraphicsDrawText:
			return p.GraphicsDrawTextArgumentsValid(parts, start)
		case methodValidationGraphicsDrawGWithRotate:
			return p.GraphicsDrawGWithRotateArgumentsValid(parts, start)
		}
	}
	if command == "REPLACE" && p.Dialect == EMEE && len(parts) == 4 {
		return p.ReplaceArgumentsValid(parts)
	}
	if len(signature.Variants) != 0 {
		return p.MethodVariantsValid(signature.Variants, parts, start)
	}
	return p.MethodVariantValid(signature.Arguments, minimum, parts, start, signature.RejectNulls, signature.Nullable)
}

func (p *SemanticContext) FindCharaArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodReferenceRoleValid(parts[0], methodReferenceCharacter, true); !valid {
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

func (p *SemanticContext) GraphicsDrawTextArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) < 2 || len(parts) > 4 {
		return start, "method argument count does not match", false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[0], KnownValueNumeric, true); !valid {
		return offset, message, false
	}
	if offset, message, valid := p.MethodFieldTypeValid(parts[1], KnownValueString, true); !valid {
		return offset, message, false
	}
	if len(parts) == 3 {
		return p.MethodFieldTypeValid(parts[2], KnownValueNumeric, false)
	}
	for _, field := range parts[2:] {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) GraphicsDrawGWithRotateArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) != 3 && len(parts) != 5 {
		return start, "method argument count does not match", false
	}
	for _, field := range parts {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) MethodVariantsValid(variants [][]KnownValueType, parts []SyntaxSpan, start int) (int, string, bool) {
	matched := false
	var firstOffset int
	var firstMessage string
	for _, arguments := range variants {
		if len(arguments) != len(parts) {
			continue
		}
		matched = true
		offset, message, valid := p.MethodVariantValid(arguments, len(arguments), parts, start, true, nil)
		if valid {
			return 0, "", true
		}
		if firstMessage == "" {
			firstOffset, firstMessage = offset, message
		}
	}
	if matched {
		return firstOffset, firstMessage, false
	}
	return start, "method argument count does not match", false
}

func (p *SemanticContext) MethodVariadicValid(signature MethodSignature, parts []SyntaxSpan, start int) (int, string, bool) {
	uncertain := false
	first := KnownValueUnknown
	for n, field := range parts {
		left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
		if left == right {
			if uncertain {
				return 0, "", true
			}
			return left, "method contains an omitted argument", false
		}
		tokens, err := p.LexSyntaxRange(left, right)
		if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
			uncertain = true
			continue
		}
		if !uncertain && BuiltinScalarIndexesMissing(tokens, p.Dialect) {
			return left, "scalar variable requires indexes", false
		}
		actual := KnownExpressionTypeForDialect(tokens, p.Dialect)
		if actual == KnownValueUnknown {
			uncertain = true
			continue
		}
		if signature.SameAsFirst {
			if n == 0 {
				first = actual
				continue
			}
			if first != KnownValueUnknown && actual != first {
				if uncertain {
					return 0, "", true
				}
				return left, "method argument has an incompatible type", false
			}
			continue
		}
		if !CommandTypeMatches(signature.Variadic, actual) {
			if uncertain {
				return 0, "", true
			}
			return left, "method argument has an incompatible type", false
		}
	}
	if len(parts) < signature.Minimum {
		if uncertain {
			return 0, "", true
		}
		return start, "method argument count does not match", false
	}
	if uncertain {
		return 0, "", true
	}
	return 0, "", true
}

func (p *SemanticContext) MethodMatrixArgumentsValid(kind MethodMatrixKind, nullable bool, parts []SyntaxSpan, start int) (int, string, bool) {
	if kind == methodMatrixSprite {
		if len(parts) != 2 && len(parts) != 4 && len(parts) != 6 && len(parts) != 7 {
			return start, "method argument count does not match", false
		}
		expected := []KnownValueType{KnownValueNumeric, KnownValueString}
		for len(expected) < len(parts) && len(expected) < 6 {
			expected = append(expected, KnownValueNumeric, KnownValueNumeric)
		}
		if len(parts) == 7 {
			expected = append(expected, KnownValueUnknown)
		}
		return p.MethodMatrixFieldsValid(expected, nullable, parts, start)
	}
	if len(parts) != 10 && len(parts) != 11 {
		return start, "method argument count does not match", false
	}
	expected := make([]KnownValueType, 10)
	for i := range expected {
		expected[i] = KnownValueNumeric
	}
	if len(parts) == 11 {
		expected = append(expected, KnownValueUnknown)
	}
	return p.MethodMatrixFieldsValid(expected, nullable, parts, start)
}

func (p *SemanticContext) MethodMatrixFieldsValid(expected []KnownValueType, nullable bool, parts []SyntaxSpan, start int) (int, string, bool) {
	for n, field := range parts {
		left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
		if left == right {
			if nullable && n == len(parts)-1 && expected[n] == KnownValueUnknown {
				return 0, "", true
			}
			return left, "method contains an omitted argument", false
		}
		tokens, err := p.LexSyntaxRange(left, right)
		if err != nil || ExpressionNeedsDeferral(tokens, p.Dialect) {
			return 0, "", true
		}
		if expected[n] == KnownValueUnknown {
			if matrixVariableKnown, matrixValid := p.MethodMatrixVariableValid(tokens); matrixVariableKnown {
				if !matrixValid {
					return left, "method argument has an incompatible type", false
				}
			}
			continue
		}
		if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
			return left, "scalar variable requires indexes", false
		}
		actual := KnownExpressionTypeForDialect(tokens, p.Dialect)
		if actual == KnownValueUnknown {
			continue
		}
		if !CommandTypeMatches(expected[n], actual) {
			return left, "method argument has an incompatible type", false
		}
	}
	return 0, "", true
}

func (p *SemanticContext) GetBitArgumentsValid(parts []SyntaxSpan, start int) (int, string, bool) {
	if len(parts) != 2 {
		return start, "method argument count does not match", false
	}
	for _, field := range parts {
		if offset, message, valid := p.MethodFieldTypeValid(field, KnownValueNumeric, true); !valid {
			return offset, message, false
		}
	}
	left, right := ExtraFieldBoundsWithSpace(p.Src, parts[1], p.AllowFullwidthSpace)
	tokens, err := p.LexSyntaxRange(left, right)
	if err != nil {
		return 0, "", true
	}
	value, kind := DirectIntegerLiteral(tokens)
	if kind != KnownValueNumeric {
		return 0, "", true
	}
	if value < 0 || value > 63 {
		return left, "bit index literal is outside 0..63", false
	}
	return 0, "", true
}

func (p *SemanticContext) MethodMatrixVariableValid(tokens []ExprToken) (bool, bool) {
	name, ok := matrixBuiltinName(tokens)
	if !ok {
		if KnownExpressionTypeForDialect(tokens, p.Dialect) != KnownValueUnknown {
			return true, false
		}
		return false, false
	}
	info, known := BuiltinVariableInfoByName(name, p.Dialect)
	if !known {
		return false, false
	}
	return matrixBuiltinIndexesValid(tokens, info)
}

func matrixBuiltinName(tokens []ExprToken) (string, bool) {
	tokens = stripExpressionParens(tokens)
	if len(tokens) > 0 && tokens[0].Kind == ExprOperator && string(tokens[0].Text) == "+" {
		tokens = stripExpressionParens(tokens[1:])
	}
	if len(tokens) == 0 || tokens[0].Kind != ExprIdentifier {
		return "", false
	}
	if len(tokens) == 1 {
		return string(tokens[0].Text), true
	}
	if string(tokens[1].Text) != ":" {
		return "", false
	}
	return string(tokens[0].Text), true
}

func matrixBuiltinIndexesValid(tokens []ExprToken, info BuiltinVariable) (bool, bool) {
	if info.Value != KnownValueNumeric || (info.Rank != 2 && info.Rank != 3) {
		return true, false
	}
	tokens = stripExpressionParens(tokens)
	if len(tokens) == 1 {
		return true, true
	}
	if len(tokens) < 3 || string(tokens[1].Text) != ":" {
		return false, false
	}
	start, depth, indexes := 2, 0, 0
	for i := 2; i <= len(tokens); i++ {
		boundary := i == len(tokens)
		if i < len(tokens) {
			switch string(tokens[i].Text) {
			case "(":
				depth++
			case ")":
				if depth > 0 {
					depth--
				}
			case ":":
				if depth == 0 {
					boundary = true
				}
			}
		}
		if !boundary {
			continue
		}
		if start == i {
			return true, false
		}
		if _, kind := DirectIntegerLiteral(tokens[start:i]); kind != KnownValueNumeric {
			return false, false
		}
		indexes++
		start = i + 1
	}
	if indexes == int(info.Rank) {
		return true, !info.Character
	}
	if info.Character && indexes == int(info.Rank)+1 {
		return true, true
	}
	return true, false
}

func (p *SemanticContext) MethodVariantValid(arguments []KnownValueType, minimum int, parts []SyntaxSpan, start int, rejectNulls bool, nullable []bool) (int, string, bool) {
	if len(parts) < minimum || len(parts) > len(arguments) {
		return start, "method argument count does not match", false
	}
	for n, field := range parts {
		left, right := ExtraFieldBoundsWithSpace(p.Src, field, p.AllowFullwidthSpace)
		if left == right {
			if n >= minimum {
				if rejectNulls && (n >= len(nullable) || !nullable[n]) {
					return left, "method contains an omitted argument", false
				}
				continue
			}
			return left, "method contains an omitted argument", false
		}
		tokens, err := p.LexSyntaxRange(left, right)
		if err != nil {
			return 0, "", true
		}
		if ExpressionNeedsDeferral(tokens, p.Dialect) {
			return 0, "", true
		}
		if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
			return left, "scalar variable requires indexes", false
		}
		if !CommandTypeMatches(arguments[n], KnownExpressionTypeForDialect(tokens, p.Dialect)) {
			return left, "method argument has an incompatible type", false
		}
	}
	return 0, "", true
}
