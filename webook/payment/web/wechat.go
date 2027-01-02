package web

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/webook-project/webook/webook/payment/service/wechat"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/wechatpay-apiv3/wechatpay-go/core/notify"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments"
)

type notifyParser interface {
	ParseNotifyRequest(ctx context.Context, request *http.Request, content interface{}) (*notify.Request, error)
}

type callbackHandler interface {
	HandleCallback(ctx context.Context, txn *payments.Transaction) error
}

type WechatHandler struct {
	handler   notifyParser
	l         logger.LoggerV1
	nativeSvc callbackHandler
}

func NewWechatHandler(handler *notify.Handler,
	nativeSvc *wechat.NativePaymentService,
	l logger.LoggerV1) *WechatHandler {
	h := &WechatHandler{
		l: l,
	}
	if handler != nil {
		h.handler = handler
	}
	if nativeSvc != nil {
		h.nativeSvc = nativeSvc
	}
	return h
}

func (h *WechatHandler) RegisterRoutes(server *gin.Engine) {
	server.GET("/hello", func(context *gin.Context) {
		context.String(http.StatusOK, "我进来了")
	})
	// 微信支付回调不能用 ginx.Wrap，必须按微信支付 v3 规范返回精确的 HTTP 状态码
	server.POST("/pay/callback", h.HandleNative)
}

func (h *WechatHandler) HandleNative(ctx *gin.Context) {
	txn := new(payments.Transaction)
	_, err := h.handler.ParseNotifyRequest(ctx.Request.Context(), ctx.Request, txn)
	if err != nil {
		if h.l != nil {
			h.l.Error("解析微信支付回调失败", logger.Error(err))
		}
		ctx.JSON(http.StatusBadRequest, gin.H{
			"code":    "FAIL",
			"message": "解析回调请求失败",
		})
		return
	}
	err = h.nativeSvc.HandleCallback(ctx.Request.Context(), txn)
	if err != nil {
		if h.l != nil {
			h.l.Error("处理微信支付回调失败", logger.Error(err))
		}
		ctx.JSON(http.StatusInternalServerError, gin.H{
			"code":    "FAIL",
			"message": err.Error(),
		})
		return
	}
	ctx.JSON(http.StatusOK, gin.H{
		"code":    "SUCCESS",
		"message": "OK",
	})
}
