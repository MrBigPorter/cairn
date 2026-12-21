package identity

// PrincipalType is the explicit identity type of a principal or participant.
type PrincipalType string

const (
	PrincipalTypeHuman    PrincipalType = "HUMAN"
	PrincipalTypeBot      PrincipalType = "BOT"
	PrincipalTypeAgent    PrincipalType = "AGENT"
	PrincipalTypeOperator PrincipalType = "OPERATOR"
	PrincipalTypeService  PrincipalType = "SERVICE"
)

// Valid reports whether t is a known principal type.
func (t PrincipalType) Valid() bool {
	switch t {
	case PrincipalTypeHuman, PrincipalTypeBot, PrincipalTypeAgent, PrincipalTypeOperator, PrincipalTypeService:
		return true
	default:
		return false
	}
}
