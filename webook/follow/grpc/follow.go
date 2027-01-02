package grpc

import (
	"context"
	"errors"

	followv1 "github.com/webook-project/webook/webook/api/proto/gen/follow/v1"
	"github.com/webook-project/webook/webook/follow/domain"
	"github.com/webook-project/webook/webook/follow/repository"
	"github.com/webook-project/webook/webook/follow/service"
	"google.golang.org/grpc"
)

type FollowServiceServer struct {
	followv1.UnimplementedFollowServiceServer
	svc service.FollowRelationService
}

func NewFollowRelationServiceServer(svc service.FollowRelationService) *FollowServiceServer {
	return &FollowServiceServer{
		svc: svc,
	}
}

func (f *FollowServiceServer) Register(server grpc.ServiceRegistrar) {
	followv1.RegisterFollowServiceServer(server, f)
}

func clampFollowPagination(offset, limit int64) (int64, int64) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 100
	} else if limit > 500 {
		limit = 500
	}
	return offset, limit
}

func (f *FollowServiceServer) GetFollowee(ctx context.Context, request *followv1.GetFolloweeRequest) (*followv1.GetFolloweeResponse, error) {
	offset, limit := clampFollowPagination(request.GetOffset(), request.GetLimit())
	relationList, err := f.svc.GetFollowee(ctx, request.GetFollower(), offset, limit)
	if err != nil {
		return nil, err
	}
	res := make([]*followv1.FollowRelation, 0, len(relationList))
	for _, relation := range relationList {
		res = append(res, f.convertToView(relation))
	}
	return &followv1.GetFolloweeResponse{
		FollowRelations: res,
	}, nil
}

func (f *FollowServiceServer) GetFollower(ctx context.Context, request *followv1.GetFollowerRequest) (*followv1.GetFollowerResponse, error) {
	// followv1.GetFollowerRequest proto currently only carries followee (no offset/limit fields);
	// use bounded pagination limit (500) instead of hardcoded 1000.
	offset, limit := clampFollowPagination(0, 500)
	relationList, err := f.svc.GetFollower(ctx, request.GetFollowee(), offset, limit)
	if err != nil {
		return nil, err
	}
	res := make([]*followv1.FollowRelation, 0, len(relationList))
	for _, relation := range relationList {
		res = append(res, f.convertToView(relation))
	}
	return &followv1.GetFollowerResponse{
		FollowRelations: res,
	}, nil
}

func (f *FollowServiceServer) GetFollowStatic(ctx context.Context, request *followv1.GetFollowStaticRequest) (*followv1.GetFollowStaticResponse, error) {
	st, err := f.svc.GetFollowStatics(ctx, request.GetFollowee())
	if err != nil {
		return nil, err
	}
	return &followv1.GetFollowStaticResponse{
		FollowStatic: &followv1.FollowStatic{
			Followers: st.Followers,
			Followees: st.Followees,
		},
	}, nil
}

func (f *FollowServiceServer) FollowInfo(ctx context.Context, request *followv1.FollowInfoRequest) (*followv1.FollowInfoResponse, error) {
	info, err := f.svc.FollowInfo(ctx, request.GetFollower(), request.GetFollowee())
	if errors.Is(err, repository.ErrFollowRelationNotFound) {
		return &followv1.FollowInfoResponse{}, nil
	}
	if err != nil {
		return nil, err
	}
	return &followv1.FollowInfoResponse{
		FollowRelation: f.convertToView(info),
	}, nil
}

func (f *FollowServiceServer) Follow(ctx context.Context, request *followv1.FollowRequest) (*followv1.FollowResponse, error) {
	err := f.svc.Follow(ctx, request.GetFollower(), request.GetFollowee())
	return &followv1.FollowResponse{}, err
}

func (f *FollowServiceServer) CancelFollow(ctx context.Context, request *followv1.CancelFollowRequest) (*followv1.CancelFollowResponse, error) {
	err := f.svc.CancelFollow(ctx, request.GetFollower(), request.GetFollowee())
	return &followv1.CancelFollowResponse{}, err
}

func (f *FollowServiceServer) convertToView(relation domain.FollowRelation) *followv1.FollowRelation {
	return &followv1.FollowRelation{
		Followee: relation.Followee,
		Follower: relation.Follower,
	}
}
