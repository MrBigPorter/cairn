package imrepo

import (
	"fmt"

	imdomain "github.com/MrBigPorter/cairn/go/internal/modules/im/domain"
)

func imPersistenceError(operation string) error {
	return fmt.Errorf("%w: %s", imdomain.ErrServiceUnavailable, operation)
}
