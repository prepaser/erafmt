package erabasic

type Dialect uint8

const (
	CommonDialect Dialect = iota
	Emuera1824
	EMEE
)

const (
	dialectCommonMask uint8 = 1 << iota
	dialectEmueraMask
	dialectEMEEMask
	dialectAllMask = dialectCommonMask | dialectEmueraMask | dialectEMEEMask
)

func registeredDialect(mask uint8, dialect Dialect) bool {
	switch dialect {
	case Emuera1824:
		return mask&dialectEmueraMask != 0
	case EMEE:
		return mask&dialectEMEEMask != 0
	default:
		return mask&dialectCommonMask != 0
	}
}
