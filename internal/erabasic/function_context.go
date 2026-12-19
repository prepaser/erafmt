package erabasic

import (
	"bytes"
	"strings"
)

type Declaration struct {
	Value  KnownValueType
	Rank   uint8
	Proven bool
}

type PendingDeclaration struct {
	Name string
	Info Declaration
}

type FunctionContext struct {
	FunctionStart       int
	FunctionName        string
	EventFunctionKnown  bool
	EventFunctionExact  bool
	SystemFunctionKnown bool
	PrivateDeclarations map[string]Declaration
	Scoped              ScopedVariables
	SharpAttributes     sharpAttributeFlags
	SharpFunctionKind   string
	SharpStateUnknown   bool
	LocalSizeSeen       [2]bool
	DollarLabels        map[string]bool
	LabelsUnknown       bool
}

type ScopedVariables struct {
	names   map[string]bool
	unknown bool
}

func (v ScopedVariables) shadows(name []byte) bool {
	return v.unknown || len(v.names) != 0 && v.names[strings.ToUpper(string(name))]
}

func containsScopedVariable(tokens []ExprToken) bool {
	for i := range tokens {
		if tokens[i].scoped {
			return true
		}
	}
	return false
}

// VARI and VARS are visible even before the instruction.
func (s *DocumentSession) CollectScopedVariables(start int) {
	s.Scoped = ScopedVariables{}
	lookahead := ScanContext{Session: &DocumentSession{Src: s.Src, Lines: s.Lines, ContinuationSeparator: s.ContinuationSeparator}}
	skipping := false
	for i := start; i < len(s.Lines); i++ {
		line := s.Lines[i]
		body := s.Src[line.IndentEnd:line.BodyEnd]
		if len(body) == 0 {
			continue
		}
		firstEnd := -1
		if !skipping && body[0] == '{' && ContinuationOpening(body, s.AllowFullwidthSpace) {
			lookahead.Session.ParseSegments = lookahead.Session.ParseSegments[:0]
			input, ok := lookahead.CollectContinuation(i)
			if !ok {
				return
			}
			if s.ContinuationSeparator == nil && len(input.Segments) > 0 {
				firstEnd = input.Segments[0].LogicalEnd
			}
			body, i = input.Logical, input.Last
		}
		head, prefix, _, _ := HeadOfWithSpaceDialect(body, s.AllowFullwidthSpace, s.Dialect)
		if ClassifySourceHead(head) == SourceHeadDirective {
			if end := bytes.IndexByte(head, ']'); end > 0 {
				word, _, _ := PreprocessorFields(head, end, s.AllowFullwidthSpace)
				switch string(word) {
				case "SKIPSTART":
					skipping = true
				case "SKIPEND":
					skipping = false
				}
			}
			continue
		}
		if skipping || len(head) == 0 {
			continue
		}
		if head[0] == '@' {
			return
		}
		const wordEnd = len("VARS")
		if !InputSpaceAt(head, wordEnd, s.AllowFullwidthSpace) {
			continue
		}
		if !bytes.EqualFold(head[:wordEnd], []byte("VARS")) && !bytes.EqualFold(head[:wordEnd], []byte("VARI")) {
			continue
		}
		name := head[wordEnd:]
		if end := bytes.IndexAny(name, ",=;"); end >= 0 {
			name = name[:end]
		}
		if BytesHasAlias(name) || firstEnd >= 0 && prefix+wordEnd+len(name) >= firstEnd {
			// The runtime separator can be part of the variable name.
			s.Scoped.unknown = true
			continue
		}
		if s.Scoped.names == nil {
			s.Scoped.names = make(map[string]bool)
		}
		s.Scoped.names[strings.ToUpper(string(bytes.TrimSpace(name)))] = true
	}
}

type ContinuationContextCandidate struct {
	Head               []byte
	Function           FunctionContext
	PendingDeclaration PendingDeclaration
	PendingLabel       string
}

type sharpAttributeFlags uint8

const (
	SharpAttributeSingle sharpAttributeFlags = 1 << iota
	sharpAttributeLater
	sharpAttributePri
	sharpAttributeOnly
)

func sharpAttributeFlag(name string) sharpAttributeFlags {
	switch name {
	case "SINGLE":
		return SharpAttributeSingle
	case "LATER":
		return sharpAttributeLater
	case "PRI":
		return sharpAttributePri
	case "ONLY":
		return sharpAttributeOnly
	default:
		return 0
	}
}

func (c *FunctionContext) CommitContinuationCandidate(candidate ContinuationContextCandidate, labelAccepted, declarationAccepted, proven bool) {
	head := candidate.Head
	dollar := len(head) > 0 && head[0] == '$'
	sharp := len(head) > 0 && head[0] == '#'
	if dollar {
		if proven && labelAccepted {
			if candidate.PendingLabel != "" {
				if c.DollarLabels == nil {
					c.DollarLabels = make(map[string]bool)
				}
				c.DollarLabels[candidate.PendingLabel] = true
			}
			c.LabelsUnknown = candidate.Function.LabelsUnknown
		} else {
			c.LabelsUnknown = true
		}
	}
	if sharp {
		if proven && declarationAccepted {
			if decl := candidate.PendingDeclaration; decl.Name != "" {
				c.PrivateDeclarations[decl.Name] = decl.Info
			}
			c.SharpAttributes = candidate.Function.SharpAttributes
			c.SharpFunctionKind = candidate.Function.SharpFunctionKind
			c.LocalSizeSeen = candidate.Function.LocalSizeSeen
		} else {
			c.SharpStateUnknown = true
		}
	}
}
