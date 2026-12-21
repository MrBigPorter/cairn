package identityrepo

import (
	"context"

	"gorm.io/gorm"

	"github.com/MrBigPorter/cairn/go/internal/platform/database"
)

// base resolves the active transaction or fallback handle and maps availability
// failures to the identity persistence error.
type base struct {
	db *gorm.DB
}

func (b base) resolve(ctx context.Context, operation string) (*gorm.DB, error) {
	db, err := database.Resolve(ctx, b.db)
	if err != nil {
		return nil, persistenceError(operation)
	}
	return db, nil
}
