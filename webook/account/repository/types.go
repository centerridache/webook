package repository

import (
	"context"
	"github.com/webook-project/webook/webook/account/domain"
)

type AccountRepository interface {
	AddCredit(ctx context.Context, c domain.Credit) error
}
