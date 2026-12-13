package erabasic

import (
	"bytes"
	"strings"
)

type registeredMode uint8

const (
	RegisteredScalar registeredMode = iota
	RegisteredFields
	RegisteredForm
	RegisteredPrintV
	RegisteredRaw
	RegisteredNoArg
	RegisteredInput
	RegisteredTimedInput
	RegisteredInputS
	RegisteredArraySort
	RegisteredSortChara
	RegisteredHTMLTagSplit
	RegisteredVariable
	RegisteredDTColumnOptions
	RegisteredFormAny
	RegisteredBit
	RegisteredSetter
)

type RegisteredSpec struct {
	Mode      registeredMode
	Min       uint8
	Max       uint8
	Dialects  uint8
	Unbounded bool
}

var registeredCommandSpecs = buildRegisteredCommandSpecs()

func buildRegisteredCommandSpecs() map[string]RegisteredSpec {
	m := make(map[string]RegisteredSpec)
	add := func(mode registeredMode, min, max uint8, dialects uint8, names ...string) {
		for _, name := range names {
			m[name] = RegisteredSpec{Mode: mode, Min: min, Max: max, Dialects: dialects}
		}
	}
	addUnbounded := func(mode registeredMode, min uint8, dialects uint8, names ...string) {
		for _, name := range names {
			m[name] = RegisteredSpec{Mode: mode, Min: min, Dialects: dialects, Unbounded: true}
		}
	}
	const all = dialectAllMask
	add(RegisteredScalar, 0, 1, all, "SETFONT", "FONTSTYLE")
	add(RegisteredScalar, 1, 1, all, "LOADDATA", "ASSERT", "LOADCHARA", "LOADVAR", "TOOLTIP_SETDELAY", "TOOLTIP_SETDURATION")
	add(RegisteredFields, 0, 1, all, "PRINTCPERLINE", "SAVENOS")
	add(RegisteredFields, 1, 2, all, "HTML_PRINT")
	add(RegisteredFields, 1, 3, all, "SETCOLOR", "SETBGCOLOR")
	add(RegisteredFields, 2, 2, all, "PRINTBUTTON", "PRINTBUTTONC", "PRINTBUTTONLC")
	add(RegisteredFields, 3, 3, all, "BAR", "BARL")
	add(RegisteredFields, 2, 2, all, "TWAIT", "SWAPCHARA", "COPYCHARA")
	addUnbounded(RegisteredFields, 1, all, "ADDCHARA", "ADDSPCHARA", "ADDCOPYCHARA", "PICKUPCHARA", "DELCHARA")
	add(RegisteredFields, 2, 2, all, "SAVEDATA")
	addUnbounded(RegisteredFields, 3, all, "SAVECHARA")
	add(RegisteredFields, 3, 255, all, "SAVEVAR")
	add(RegisteredFields, 3, 3, all, "ARRAYREMOVE")
	add(RegisteredFields, 3, 5, all, "ARRAYSHIFT")
	add(RegisteredFields, 2, 2, all, "ARRAYCOPY")
	add(RegisteredArraySort, 1, 4, all, "ARRAYSORT")
	add(RegisteredSortChara, 0, 2, all, "SORTCHARA")
	add(RegisteredHTMLTagSplit, 1, 3, all, "HTML_TAGSPLIT")
	add(RegisteredInput, 0, 3, all, "INPUT", "ONEINPUT")
	add(RegisteredTimedInput, 2, 6, all, "TINPUT", "TINPUTS", "TONEINPUT", "TONEINPUTS")
	add(RegisteredInputS, 0, 2, all, "INPUTS", "ONEINPUTS")
	add(RegisteredInput, 0, 3, dialectEMEEMask, "BINPUT", "ONEBINPUT")
	add(RegisteredInputS, 0, 2, dialectEMEEMask, "BINPUTS", "ONEBINPUTS")
	add(RegisteredForm, 0, 0, all, "THROW", "PUTFORM", "PRINTPLAINFORM", "DEBUGPRINTFORM", "DEBUGPRINTFORML", "STRLENFORM", "STRLENFORMU", "ENCODETOUNI", "REUSELASTLINE")
	add(RegisteredBit, 2, 255, all, "SETBIT", "CLEARBIT", "INVERTBIT")
	add(RegisteredSetter, 0, 255, all, "VARSET", "CVARSET", "POWER")
	add(RegisteredForm, 1, 1, all, "DRAWLINEFORM")
	add(RegisteredNoArg, 0, 0, all, "WAIT", "FORCEWAIT", "WAITANYKEY")
	add(RegisteredRaw, 0, 0, dialectEMEEMask, "PRINTN")
	add(RegisteredPrintV, 0, 0, dialectEMEEMask, "PRINTVN")
	add(RegisteredScalar, 1, 1, dialectEMEEMask, "PRINTSN")
	add(RegisteredForm, 0, 0, dialectEMEEMask, "PRINTFORMN")
	add(RegisteredScalar, 1, 1, dialectEMEEMask, "PRINTFORMSN")
	add(
		RegisteredNoArg,
		0,
		0,
		all,
		"RESETCOLOR",
		"RESETBGCOLOR",
		"FONTBOLD",
		"FONTITALIC",
		"FONTREGULAR",
		"SAVEGLOBAL",
		"LOADGLOBAL",
		"RESETDATA",
		"RESETGLOBAL",
		"DEBUGCLEAR",
		"DUMPRAND",
		"INITRAND",
		"RESTART",
		"SAVEGAME",
		"LOADGAME",
		"ADDVOIDCHARA",
	)
	add(RegisteredRaw, 0, 0, all, "BEGIN", "CALLEVENT", "ALIGNMENT", "SETCOLORBYNAME", "SETBGCOLORBYNAME", "STRLEN", "STRLENU")
	add(RegisteredRaw, 0, 0, dialectEMEEMask, "FORCE_BEGIN")
	add(RegisteredScalar, 0, 1, all, "AWAIT", "INPUTMOUSEKEY", "RANDOMIZE")
	add(RegisteredNoArg, 0, 0, dialectEMEEMask, "INPUTANY", "STOPBGM", "STOPSOUND", "UPDATECHECK", "HTML_PRINT_ISLAND_CLEAR", "CLEARBGIMAGE")
	add(RegisteredScalar, 0, 1, dialectEMEEMask, "BREAKBUTTON")
	add(RegisteredScalar, 1, 1, dialectEMEEMask, "SETBGMVOLUME", "SETSOUNDVOLUME", "TOOLTIP_SETFONTSIZE", "TOOLTIP_CUSTOM", "TOOLTIP_FORMAT", "TOOLTIP_IMG", "PLAYBGM", "TOOLTIP_SETFONT")
	add(RegisteredFields, 1, 2, dialectEMEEMask, "PLAYSOUND", "HTML_PRINT_ISLAND")
	add(RegisteredFields, 2, 2, all, "TOOLTIP_SETCOLOR")
	add(RegisteredVariable, 1, 1, all, "VARSIZE")
	add(RegisteredDTColumnOptions, 4, 255, dialectEMEEMask, "DT_COLUMN_OPTIONS")
	add(RegisteredFormAny, 1, 255, dialectEMEEMask, "SETBGIMAGE", "REMOVEBGIMAGE")
	return m
}

func RegisteredCommandSpec(command string, dialect Dialect) (RegisteredSpec, bool) {
	spec, ok := registeredCommandSpecs[command]
	return spec, ok && registeredDialect(spec.Dialects, dialect)
}

const baseMethodsWithoutSignatures = `
CBGCLEAR CBGCLEARBUTTON CBGREMOVEBMAP ENCODETOUNI GETTIME POWER PRINTCPERLINE SAVENOS VARSIZE`
const modernMethodsWithoutSignatures = `
ARRAYMSORTEX DT_COLUMN_NAMES DT_ROW_SET ENUMFUNCBEGINSWITH ENUMFUNCENDSWITH ENUMFUNCWITH ENUMMACROBEGINSWITH
ENUMMACROENDSWITH ENUMMACROWITH ENUMVARBEGINSWITH ENUMVARENDSWITH ENUMVARWITH ERDNAME MAP_GETKEYS
XML_ADDATTRIBUTE XML_ADDATTRIBUTE_BYNAME XML_DOCUMENT XML_EXIST XML_RELEASE XML_REMOVEATTRIBUTE
XML_REMOVEATTRIBUTE_BYNAME XML_REPLACE XML_REPLACE_BYNAME XML_SET XML_SET_BYNAME XML_TOSTR`

var builtinMethodMasks = buildBuiltinMethodMasks()

func buildBuiltinMethodMasks() map[string]uint8 {
	m := make(map[string]uint8)
	for name := range strings.FieldsSeq(baseMethodsWithoutSignatures) {
		m[name] = dialectAllMask
	}
	for name := range simpleMethodSignatures {
		m[name] = dialectAllMask
	}
	for name := range strings.FieldsSeq(modernMethodsWithoutSignatures) {
		m[name] = dialectEMEEMask
	}
	for name := range modernMethodSignatures {
		m[name] |= dialectEMEEMask
	}
	return m
}

func ReservedBuiltinMethod(name string) bool {
	_, ok := builtinMethodMasks[name]
	return ok
}

func BuiltinMethodAvailable(command string, dialect Dialect) bool {
	if ReservedInstruction(command) && (command != "OUTPUTLOG" || dialect != EMEE) {
		return false
	}
	mask, ok := builtinMethodMasks[command]
	return ok && registeredDialect(mask, dialect)
}

type extraCommandKind uint8

const (
	extraNone extraCommandKind = iota
	ExtraTimes
	ExtraVariable
	ExtraSplit
	ExtraSwap
)

func ExtraCommand(command string) extraCommandKind {
	switch command {
	case "TIMES":
		return ExtraTimes
	case "PRINTDATA", "PRINTDATAL", "PRINTDATAW", "PRINTDATAK", "PRINTDATAKL", "PRINTDATAD", "PRINTDATADL", "PRINTDATADW", "STRDATA":
		return ExtraVariable
	case "SPLIT":
		return ExtraSplit
	case "SWAP":
		return ExtraSwap
	default:
		return extraNone
	}
}

func (p *SemanticContext) RegisteredBody(head []byte, wordEnd int) (int, int, int, bool) {
	return RegisteredBodyWithSpace(head, wordEnd, p.AllowFullwidthSpace, p.ScanSession(head, 0, len(head)))
}

func (p *SemanticContext) InstructionBody(head []byte, wordEnd int) ([]byte, int, int, int, bool) {
	return InstructionBodyWithSpace(head, wordEnd, p.AllowFullwidthSpace, p.ScanSession(head, 0, len(head)))
}

func (p *SemanticContext) RegisteredFieldValid(command string, index, left, right int) bool {
	switch command {
	case "ARRAYREMOVE", "ARRAYSHIFT":
		return index != 0 || p.VariableArgument(left, right)
	case "PRINTCPERLINE", "SAVENOS":
		return p.VariableArgument(left, right)
	default:
		return true
	}
}

func (p *SemanticContext) VariableArgument(left, right int) bool {
	return p.variableArgument(left, right, false)
}

func (p *SemanticContext) variableArgument(left, right int, builtinTypes bool) bool {
	left = TrimInputLeft(p.Src, left, right, p.AllowFullwidthSpace)
	right = TrimInputRight(p.Src, left, right, p.AllowFullwidthSpace)
	src := p.Src[left:right]
	if bytes.Contains(src, []byte("[[")) {
		return true
	}
	session := p.ScanSession(p.Src, left, right)
	session.BuiltinTypes = builtinTypes
	tokens, err := session.LexRange(ExpressionSourceOriginal, 0, len(src), 0)
	return err == nil && variableArgumentShape(tokens)
}

func (p *SemanticContext) CommandFieldMayExpand(left, right int) bool {
	tokens, err := p.CommandFieldTokens(left, right)
	return err == nil && CommandMacroPossibleForDialect(tokens, p.Dialect)
}

func (p *SemanticContext) CommandRawTypeValid(expected KnownValueType, left, right int) bool {
	tokens, err := p.CommandFieldTokens(left, right)
	if err != nil || CommandMacroPossibleForDialect(tokens, p.Dialect) || SetterMacroPossibleForDialect(tokens, p.Dialect) {
		return true
	}
	if BuiltinScalarIndexesMissing(tokens, p.Dialect) {
		return false
	}
	return CommandTypeMatches(expected, KnownExpressionTypeForDialect(tokens, p.Dialect))
}
