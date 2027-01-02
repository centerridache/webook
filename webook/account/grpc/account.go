package grpc

import (
	"context"
	"errors"

	"github.com/ecodeclub/ekit/slice"
	"github.com/webook-project/webook/webook/account/domain"
	"github.com/webook-project/webook/webook/account/service"
	accountv1 "github.com/webook-project/webook/webook/api/proto/gen/account/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AccountServiceServer struct {
	accountv1.UnimplementedAccountServiceServer
	svc service.AccountService
}

func NewAccountServiceServer(svc service.AccountService) *AccountServiceServer {
	return &AccountServiceServer{svc: svc}
}

func (a *AccountServiceServer) Credit(ctx context.Context,
	req *accountv1.CreditRequest) (*accountv1.CreditResponse, error) {
	if req == nil || len(req.Items) == 0 {
		return nil, status.Error(codes.InvalidArgument, "credit items must not be empty")
	}
	for _, itm := range req.Items {
		if itm == nil || itm.Amt < 0 {
			return nil, status.Error(codes.InvalidArgument, "credit item amount must be non-negative")
		}
	}
	err := a.svc.Credit(ctx, a.toDomain(req))
	if err != nil {
		if errors.Is(err, service.ErrInvalidCredit) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, err
	}
	return &accountv1.CreditResponse{}, nil
}

func (a *AccountServiceServer) toDomain(c *accountv1.CreditRequest) domain.Credit {
	return domain.Credit{
		Biz:   c.Biz,
		BizId: c.BizId,
		Items: slice.Map(c.Items, func(idx int, src *accountv1.CreditItem) domain.CreditItem {
			return a.itemToDomain(src)
		}),
	}
}

func (a *AccountServiceServer) itemToDomain(c *accountv1.CreditItem) domain.CreditItem {
	return domain.CreditItem{
		Account: c.Account,
		Amt:     c.Amt,
		Uid:     c.Uid,
		// 两者取值都是一样的，我偷个懒，直接转
		AccountType: domain.AccountType(c.AccountType),
		Currency:    c.Currency,
	}
}

func (a *AccountServiceServer) Register(server *grpc.Server) {
	accountv1.RegisterAccountServiceServer(server, a)
}
