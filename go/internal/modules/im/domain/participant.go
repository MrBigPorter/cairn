// Package im defines IM domain entities owned by the IM module.
package im

import "time"

// ParticipantStatus is the lifecycle status of an IM participant projection.
type ParticipantStatus string

const (
	ParticipantStatusActive   ParticipantStatus = "ACTIVE"
	ParticipantStatusDisabled ParticipantStatus = "DISABLED"
)

// Valid reports whether s is a known participant status.
func (s ParticipantStatus) Valid() bool {
	return s == ParticipantStatusActive || s == ParticipantStatusDisabled
}

// Active reports whether s is the enabled participant status.
func (s ParticipantStatus) Active() bool {
	return s == ParticipantStatusActive
}

// ParticipantType is the explicit type of an IM participant.
type ParticipantType string

const (
	ParticipantTypeHuman    ParticipantType = "HUMAN"
	ParticipantTypeBot      ParticipantType = "BOT"
	ParticipantTypeAgent    ParticipantType = "AGENT"
	ParticipantTypeOperator ParticipantType = "OPERATOR"
	ParticipantTypeService  ParticipantType = "SERVICE"
)

// Valid reports whether t is a known participant type.
func (t ParticipantType) Valid() bool {
	switch t {
	case ParticipantTypeHuman, ParticipantTypeBot, ParticipantTypeAgent, ParticipantTypeOperator, ParticipantTypeService:
		return true
	default:
		return false
	}
}

// Participant is the IM projection of a platform principal. It intentionally
// holds no display or business fields.
type Participant struct {
	ID              string
	AppID           string
	PrincipalID     string
	ParticipantType ParticipantType
	Status          ParticipantStatus
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Active reports whether the participant is enabled.
func (p Participant) Active() bool {
	return p.Status.Active()
}

// ParticipantProjectionInput requests creation or reuse of the IM participant
// projection for a principal.
type ParticipantProjectionInput struct {
	AppID           string
	PrincipalID     string
	ParticipantType ParticipantType
}

// ParticipantProjection is the minimal IM participant projection exposed to
// other modules through an adapter.
type ParticipantProjection struct {
	ID          string
	AppID       string
	PrincipalID string
	Status      ParticipantStatus
}
