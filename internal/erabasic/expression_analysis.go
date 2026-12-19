package erabasic

import "bytes"

type ExpressionCheck uint8

const (
	CheckTypes ExpressionCheck = iota
	CheckBoundaries
	CheckShape
)

type ExpressionAnalysis struct {
	Start       int
	End         int
	Tokens      []ExprToken
	Unsupported bool
}

func (s *ExpressionSession) VerifyExpression(formatted []byte, start, end int, original []ExprToken) error {
	s.SetSource(ExpressionSourceFormatted, formatted)
	if !s.Formatted.ValidUTF8(ExpressionSourceOriginal) {
		return &ExprError{Offset: start, Msg: "invalid UTF-8"}
	}
	check, err := lexExpressionCore(s.Formatted, ExpressionSourceOriginal, formatted[start:end], start, start)
	if err != nil {
		return err
	}
	if !SameExpressionTokens(original, check) {
		return &ExprError{Offset: start, Msg: "formatting changed expression tokens"}
	}
	return nil
}

func SameExpressionTokens(a, b []ExprToken) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind {
			return false
		}
		if a[i].Kind == ExprForm {
			if a[i].FormMode != b[i].FormMode || !bytes.Equal(a[i].Fingerprint, b[i].Fingerprint) {
				return false
			}
			continue
		}
		if !bytes.Equal(a[i].Text, b[i].Text) {
			return false
		}
	}
	return true
}

func AnalyzeExpressionWithSession(session *ExpressionSession, source ExpressionSourceID, src []byte, cacheStart int, caseMode bool, check ExpressionCheck) (ExpressionAnalysis, error) {
	if len(src) == 0 {
		return ExpressionAnalysis{}, nil
	}
	if !session.ValidUTF8(source) {
		return ExpressionAnalysis{}, &ExprError{Msg: "invalid UTF-8"}
	}
	bodyEnd, unsupported, err := expressionBodyEndWithSession(session, source, src, cacheStart)
	if check != CheckTypes && deferredExpressionMarker(src, err) {
		return ExpressionAnalysis{Unsupported: true}, nil
	}
	if err != nil {
		return ExpressionAnalysis{}, err
	}
	result := ExpressionAnalysis{End: bodyEnd, Unsupported: unsupported}
	if unsupported {
		return result, nil
	}
	result.Start = LeadingTriviaEndWithSession(session, src[:bodyEnd])
	result.End = TrailingTriviaStartWithSession(session, src[:bodyEnd])
	if result.Start >= result.End {
		return result, nil
	}
	tokens, err := session.LexRange(source, cacheStart+result.Start, cacheStart+result.End, result.Start)
	if err != nil {
		return ExpressionAnalysis{}, err
	}
	switch check {
	case CheckShape:
		if syntaxExpressionEndsWithHash(tokens) {
			if ExpressionNeedsDeferral(tokens, session.Dialect) {
				return ExpressionAnalysis{Unsupported: true}, nil
			}
			return ExpressionAnalysis{}, expressionShapeError(tokens[len(tokens)-1], "expression has an invalid operator")
		}
		err = ProvenExpressionShape(tokens, session.Dialect, caseMode)
	case CheckBoundaries:
		err = ProvenKnownExpressionBoundaries(tokens, session.Dialect)
	}
	if err != nil {
		return ExpressionAnalysis{}, err
	}
	if !session.SkipFormTypes {
		if err := provenExpressionsValid(tokens, session.BuiltinTypes, session.Dialect); err != nil {
			return ExpressionAnalysis{}, err
		}
	}
	classifyOperators(tokens, caseMode)
	result.Tokens = tokens
	return result, nil
}
