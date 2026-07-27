package service

import (
	"context"

	"github.com/webook-project/webook/webook/account/domain"
)

type AccountService interface {
	Credit(ctx context.Context, cr domain.Credit) error
}
