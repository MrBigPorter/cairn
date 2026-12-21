package identity

// Status is the shared ACTIVE/DISABLED lifecycle status for apps, accounts,
// principals, and participant projections.
type Status string

const (
	StatusActive   Status = "ACTIVE"
	StatusDisabled Status = "DISABLED"
)

// Valid reports whether s is a known lifecycle status.
func (s Status) Valid() bool {
	return s == StatusActive || s == StatusDisabled
}

// Active reports whether s is the enabled lifecycle status.
func (s Status) Active() bool {
	return s == StatusActive
}
