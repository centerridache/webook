package web

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	rewardv1 "github.com/webook-project/webook/webook/api/proto/gen/reward/v1"
	"github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/ginx"
)

type RewardHandler struct {
	client rewardv1.RewardServiceClient
}

func NewRewardHandler(client rewardv1.RewardServiceClient) *RewardHandler {
	return &RewardHandler{client: client}
}

func (h *RewardHandler) RegisterRoutes(server *gin.Engine) {
	rg := server.Group("/reward")
	rg.POST("/detail",
		ginx.WrapBodyAndToken[GetRewardReq, jwt.UserClaims](h.GetReward))
}

type GetRewardReq struct {
	Rid int64 `json:"rid"`
}

func (h *RewardHandler) GetReward(
	ctx *gin.Context,
	req GetRewardReq,
	claims jwt.UserClaims) (ginx.Result, error) {
	if h.client == nil {
		return ginx.Result{Code: 5, Msg: "打赏服务暂不可用"}, nil
	}
	rpcCtx, cancel := context.WithTimeout(ctx.Request.Context(), 3*time.Second)
	defer cancel()
	resp, err := h.client.GetReward(rpcCtx, &rewardv1.GetRewardRequest{
		Rid: req.Rid,
		Uid: claims.Id,
	})
	if err != nil {
		return ginx.Result{
			Code: 5,
			Msg:  "系统错误",
		}, err
	}
	return ginx.Result{
		Data: resp.GetStatus().String(),
	}, nil
}

type RewardArticleReq struct {
	Aid int64 `json:"aid"`
	Amt int64 `json:"amt"`
}
