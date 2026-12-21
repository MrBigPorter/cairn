package identity

import "fmt"

// AuthorizationIdentity is the server-resolved identity used for resource
// authorization checks. It never comes from client headers or body fields.
type AuthorizationIdentity struct {
	AppID         string
	PrincipalID   string
	PrincipalType PrincipalType
	Scopes        []string
	ParticipantID string
}

// AuthorizeApp checks that the authenticated identity belongs to targetAppID.
func (i AuthorizationIdentity) AuthorizeApp(targetAppID string) error {
	if i.AppID == "" || targetAppID == "" || i.AppID != targetAppID {
		return fmt.Errorf("%w: cross-app access denied", ErrForbidden)
	}
	return nil
}

// AuthorizePrincipal checks that the authenticated identity is the target
// app-scoped principal.
func (i AuthorizationIdentity) AuthorizePrincipal(appID, principalID string) error {
	if err := i.AuthorizeApp(appID); err != nil {
		return err
	}
	if i.PrincipalID == "" || principalID == "" || i.PrincipalID != principalID {
		return fmt.Errorf("%w: principal access denied", ErrForbidden)
	}
	return nil
}

// AuthorizeParticipant checks that the authenticated identity resolves to the
// target IM participant in the target app.
func (i AuthorizationIdentity) AuthorizeParticipant(appID, participantID string) error {
	if err := i.AuthorizeApp(appID); err != nil {
		return err
	}
	if i.ParticipantID == "" || participantID == "" || i.ParticipantID != participantID {
		return fmt.Errorf("%w: participant access denied", ErrForbidden)
	}
	return nil
}
