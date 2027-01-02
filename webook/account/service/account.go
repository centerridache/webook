package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/webook-project/webook/webook/account/domain"
	"github.com/webook-project/webook/webook/account/repository"
)

var ErrInvalidCredit = errors.New("invalid credit request")

type accountService struct {
	repo repository.AccountRepository
}

func NewAccountService(repo repository.AccountRepository) AccountService {
	return &accountService{repo: repo}
}

func (a *accountService) Credit(ctx context.Context, cr domain.Credit) error {
	if len(cr.Items) == 0 {
		return fmt.Errorf("%w: items must not be empty", ErrInvalidCredit)
	}
	for _, itm := range cr.Items {
		if itm.Amt < 0 {
			return fmt.Errorf("%w: amount must be non-negative", ErrInvalidCredit)
		}
	}
	return a.repo.AddCredit(ctx, cr)
}
