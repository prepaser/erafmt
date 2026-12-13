package erabasic

var emeeOnlyInstructions = map[string]uint8{
	"CALLSHARP":              dialectEMEEMask,
	"FORCE_QUIT":             dialectEMEEMask,
	"FORCE_QUIT_AND_RESTART": dialectEMEEMask,
	"QUIT_AND_RESTART":       dialectEMEEMask,
	"SKIPLOG":                dialectEMEEMask,
	"TRYCALLF":               dialectEMEEMask,
	"TRYCALLFORMF":           dialectEMEEMask,
}

func EmeeOnlyInstruction(command string) bool {
	_, ok := emeeOnlyInstructions[command]
	return ok
}

func commandAvailability(command string, dialect Dialect) (known, available bool) {
	if command == "OUTPUTLOG" {
		return true, true
	}
	if mask, ok := emeeOnlyInstructions[command]; ok {
		return true, registeredDialect(mask, dialect)
	}
	if spec, ok := registeredCommandSpecs[command]; ok {
		return true, registeredDialect(spec.Dialects, dialect)
	}
	if mask, ok := builtinMethodMasks[command]; ok {
		return true, registeredDialect(mask, dialect)
	}
	return false, false
}

func CommandUnavailable(command string, dialect Dialect) bool {
	known, available := commandAvailability(command, dialect)
	return known && !available
}
