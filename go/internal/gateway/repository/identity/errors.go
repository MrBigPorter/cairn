package identityrepo

import (
	"fmt"

	"github.com/MrBigPorter/cairn/go/internal/gateway/domain/identity"
)

func persistenceError(operation string) error {
	return fmt.Errorf("%w: %s", identity.ErrPersistenceUnavailable, operation)
}
