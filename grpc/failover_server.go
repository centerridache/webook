package grpc

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type AlwaysFailoverServer struct {
	UnimplementedUserServiceServer
	Name string
}

var _ UserServiceServer = &AlwaysFailoverServer{}

func (s *AlwaysFailoverServer) GetById(ctx context.Context, request *GetByIdRequest) (*GetByIdResponse, error) {
	return &GetByIdResponse{
		User: &User{
			Id:   123,
			Name: "永远失败的服务端节点 + " + s.Name,
		},
	}, status.Errorf(codes.Unavailable, "%s 模拟服务端异常", s.Name)
}
