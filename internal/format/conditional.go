package format

import "github.com/prepaser/erafmt/internal/erabasic"

func (p *formatter) optionalSIFPair(first int, head []byte, prefix int) bool {
	return p.preprocessorContext().OptionalSIFPair(first, head, prefix)
}

func (p *formatter) branchesConverge(i int, branches []erabasic.State) bool {
	return p.preprocessorContext().BranchesConverge(i, branches)
}

func (p *formatter) unavailableMethodAssignment(head []byte, command string) (erabasic.AssignmentOp, bool) {
	return p.preprocessorContext().UnavailableMethodAssignment(head, command)
}
