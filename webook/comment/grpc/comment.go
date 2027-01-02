package grpc

import (
	"context"
	"errors"
	"math"
	"strconv"

	commentv1 "github.com/webook-project/webook/webook/api/proto/gen/comment/v1"
	"github.com/webook-project/webook/webook/comment/domain"
	"github.com/webook-project/webook/webook/comment/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const mdOperatorUID = "x-operator-uid"

type CommentServiceServer struct {
	// 正常我都会组合这个
	commentv1.UnimplementedCommentServiceServer

	svc service.CommentService
}

func (c *CommentServiceServer) Register(server grpc.ServiceRegistrar) {
	commentv1.RegisterCommentServiceServer(server, c)
}
func NewGrpcServer(svc service.CommentService) *CommentServiceServer {
	return &CommentServiceServer{
		svc: svc,
	}
}

func clampCommentLimit(limit int64) int64 {
	if limit <= 0 {
		return 20
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func (c *CommentServiceServer) GetMoreReplies(ctx context.Context, req *commentv1.GetMoreRepliesRequest) (*commentv1.GetMoreRepliesResponse, error) {
	cs, err := c.svc.GetMoreReplies(ctx, req.GetRid(), req.GetMaxId(), clampCommentLimit(req.GetLimit()))
	if err != nil {
		return nil, err
	}
	return &commentv1.GetMoreRepliesResponse{
		Replies: c.toDTO(cs),
	}, nil
}

func (c *CommentServiceServer) GetCommentList(ctx context.Context, request *commentv1.CommentListRequest) (*commentv1.CommentListResponse, error) {
	minID := request.GetMinId()
	// 第一次查询，这边我们认为用户没有传
	if minID <= 0 {
		// 从当前最新的评论开始取
		minID = math.MaxInt64
	}
	domainComments, err := c.svc.
		GetCommentList(ctx,
			request.GetBiz(),
			request.GetBizid(),
			minID,
			clampCommentLimit(request.GetLimit()))
	if err != nil {
		return nil, err
	}
	return &commentv1.CommentListResponse{
		Comments: c.toDTO(domainComments),
	}, nil
}

func (c *CommentServiceServer) DeleteComment(ctx context.Context, request *commentv1.DeleteCommentRequest) (*commentv1.DeleteCommentResponse, error) {
	uid, err := incomingOperatorUID(ctx)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "missing operator")
	}
	err = c.svc.DeleteComment(ctx, request.Id, uid)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrDeleteCommentForbidden):
			return nil, status.Error(codes.PermissionDenied, err.Error())
		case errors.Is(err, service.ErrDeleteCommentNotFound):
			return nil, status.Error(codes.NotFound, err.Error())
		case errors.Is(err, service.ErrDeleteCommentNoOperator):
			return nil, status.Error(codes.Unauthenticated, err.Error())
		default:
			return nil, err
		}
	}
	return &commentv1.DeleteCommentResponse{}, nil
}

func incomingOperatorUID(ctx context.Context) (int64, error) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return 0, service.ErrDeleteCommentNoOperator
	}
	vals := md.Get(mdOperatorUID)
	if len(vals) == 0 || vals[0] == "" {
		return 0, service.ErrDeleteCommentNoOperator
	}
	id, err := strconv.ParseInt(vals[0], 10, 64)
	if err != nil || id <= 0 {
		return 0, service.ErrDeleteCommentNoOperator
	}
	return id, nil
}

func (c *CommentServiceServer) CreateComment(ctx context.Context, request *commentv1.CreateCommentRequest) (*commentv1.CreateCommentResponse, error) {
	if request.GetComment() == nil {
		return nil, status.Error(codes.InvalidArgument, "comment is required")
	}
	err := c.svc.CreateComment(ctx, convertToDomain(request.GetComment()))
	return &commentv1.CreateCommentResponse{}, err
}

func (c *CommentServiceServer) toDTO(domainComments []domain.Comment) []*commentv1.Comment {
	rpcComments := make([]*commentv1.Comment, 0, len(domainComments))
	for _, domainComment := range domainComments {
		rpcComment := &commentv1.Comment{
			Id:      domainComment.Id,
			Uid:     domainComment.Commentator.ID,
			Biz:     domainComment.Biz,
			Bizid:   domainComment.BizID,
			Content: domainComment.Content,
			Ctime:   timestamppb.New(domainComment.CTime),
			Utime:   timestamppb.New(domainComment.UTime),
		}
		if domainComment.RootComment != nil {
			rpcComment.RootComment = &commentv1.Comment{
				Id: domainComment.RootComment.Id,
			}
		}
		if domainComment.ParentComment != nil {
			rpcComment.ParentComment = &commentv1.Comment{
				Id: domainComment.ParentComment.Id,
			}
		}
		rpcComments = append(rpcComments, rpcComment)
	}
	rpcCommentMap := make(map[int64]*commentv1.Comment, len(rpcComments))
	for _, rpcComment := range rpcComments {
		rpcCommentMap[rpcComment.Id] = rpcComment
	}
	for _, domainComment := range domainComments {
		rpcComment := rpcCommentMap[domainComment.Id]
		if domainComment.RootComment != nil {
			val, ok := rpcCommentMap[domainComment.RootComment.Id]
			if ok {
				rpcComment.RootComment = val
			}
		}
		if domainComment.ParentComment != nil {
			val, ok := rpcCommentMap[domainComment.ParentComment.Id]
			if ok {
				rpcComment.ParentComment = val
			} else if domainComment.ParentComment.Commentator.ID > 0 {
				rpcComment.ParentComment = &commentv1.Comment{
					Id:  domainComment.ParentComment.Id,
					Uid: domainComment.ParentComment.Commentator.ID,
				}
			}
		}
	}
	for _, domainComment := range domainComments {
		rpcComment := rpcCommentMap[domainComment.Id]
		for _, ch := range domainComment.Children {
			rpcComment.PreviewReplies = append(rpcComment.PreviewReplies, domainChildToRPC(ch, rpcCommentMap))
		}
	}
	return rpcComments
}

func domainChildToRPC(d domain.Comment, topMap map[int64]*commentv1.Comment) *commentv1.Comment {
	out := &commentv1.Comment{
		Id:      d.Id,
		Uid:     d.Commentator.ID,
		Biz:     d.Biz,
		Bizid:   d.BizID,
		Content: d.Content,
		Ctime:   timestamppb.New(d.CTime),
		Utime:   timestamppb.New(d.UTime),
	}
	if d.RootComment != nil {
		if v, ok := topMap[d.RootComment.Id]; ok {
			out.RootComment = v
		} else {
			out.RootComment = &commentv1.Comment{Id: d.RootComment.Id}
		}
	}
	if d.ParentComment != nil {
		if v, ok := topMap[d.ParentComment.Id]; ok {
			out.ParentComment = v
		} else {
			p := &commentv1.Comment{Id: d.ParentComment.Id}
			if d.ParentComment.Commentator.ID > 0 {
				p.Uid = d.ParentComment.Commentator.ID
			}
			out.ParentComment = p
		}
	}
	return out
}

func convertToDomain(comment *commentv1.Comment) domain.Comment {
	if comment == nil {
		return domain.Comment{}
	}
	domainComment := domain.Comment{
		Id:      comment.Id,
		Biz:     comment.Biz,
		BizID:   comment.Bizid,
		Content: comment.Content,
		Commentator: domain.User{
			ID: comment.Uid,
		},
	}
	if comment.GetParentComment() != nil {
		domainComment.ParentComment = &domain.Comment{
			Id: comment.GetParentComment().GetId(),
		}
	}
	if comment.GetRootComment() != nil {
		domainComment.RootComment = &domain.Comment{
			Id: comment.GetRootComment().GetId(),
		}
	}
	return domainComment
}
