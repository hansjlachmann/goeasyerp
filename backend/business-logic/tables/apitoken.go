package tables

import (
	fcodeunits "github.com/hansjlachmann/goeasyerp/backend/foundation/codeunits"
	apperrors "github.com/hansjlachmann/goeasyerp/backend/foundation/errors"
	gtables "github.com/hansjlachmann/goeasyerp/backend/generated/tables"
)

// aPITokenLogic is the business logic of table 2000000160 API_Token. The table is posted (the
// table API never writes it); routine 910 creates and revokes the tokens. The triggers are a
// second guard: only a SUPER user (or code without a user) writes a token.
type aPITokenLogic struct{}

func init() { gtables.RegisterAPITokenLogic(aPITokenLogic{}) }

// OnInsert: a SUPER user creates the token (routine 910)
func (aPITokenLogic) OnInsert(rec *gtables.APIToken) error {
	return apiTokenSuperOnly()
}

// OnModify: a SUPER user revokes the token (routine 910)
func (aPITokenLogic) OnModify(rec *gtables.APIToken) error {
	return apiTokenSuperOnly()
}

// OnDelete: tokens are kept (revoked), but a SUPER user's code may delete one
func (aPITokenLogic) OnDelete(rec *gtables.APIToken) error {
	return apiTokenSuperOnly()
}

// OnRename: a token's ID is part of the token; it is not changed
func (aPITokenLogic) OnRename(rec *gtables.APIToken) error {
	return apiTokenSuperOnly()
}

// apiTokenSuperOnly refuses a user who is not SUPER (code without a user may)
func apiTokenSuperOnly() error {
	access := fcodeunits.CurrentAccess()
	if access != nil && !access.IsSuper {
		return apperrors.APITokenSuperOnly()
	}
	return nil
}
