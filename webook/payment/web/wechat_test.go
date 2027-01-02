package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/pkg/logger"
	"github.com/wechatpay-apiv3/wechatpay-go/core"
	"github.com/wechatpay-apiv3/wechatpay-go/core/notify"
	"github.com/wechatpay-apiv3/wechatpay-go/services/payments"
)

type stubNotifyParser struct {
	txn *payments.Transaction
	err error
}

func (s *stubNotifyParser) ParseNotifyRequest(ctx context.Context, request *http.Request, content interface{}) (*notify.Request, error) {
	if s.err != nil {
		return nil, s.err
	}
	if target, ok := content.(*payments.Transaction); ok && s.txn != nil {
		*target = *s.txn
	}
	return &notify.Request{}, nil
}

type stubCallbackHandler struct {
	got *payments.Transaction
	err error
}

func (s *stubCallbackHandler) HandleCallback(ctx context.Context, txn *payments.Transaction) error {
	s.got = txn
	return s.err
}

func TestWechatHandler_PayCallback_StatusCodes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("ParseNotifyRequest error returns HTTP 400", func(t *testing.T) {
		cb := &stubCallbackHandler{}
		h := &WechatHandler{
			handler:   &stubNotifyParser{err: errors.New("invalid signature")},
			nativeSvc: cb,
			l:         logger.NewNoOpLogger(),
		}
		engine := gin.New()
		h.RegisterRoutes(engine)

		req := httptest.NewRequest(http.MethodPost, "/pay/callback", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Nil(t, cb.got)
	})

	t.Run("HandleCallback error returns HTTP 500 with FAIL body", func(t *testing.T) {
		cb := &stubCallbackHandler{err: errors.New("kafka publish failed")}
		h := &WechatHandler{
			handler: &stubNotifyParser{
				txn: &payments.Transaction{OutTradeNo: core.String("reward-1")},
			},
			nativeSvc: cb,
			l:         logger.NewNoOpLogger(),
		}
		engine := gin.New()
		h.RegisterRoutes(engine)

		req := httptest.NewRequest(http.MethodPost, "/pay/callback", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "FAIL", body["code"])
		assert.Contains(t, body["message"], "kafka publish failed")
	})

	t.Run("success returns HTTP 200", func(t *testing.T) {
		cb := &stubCallbackHandler{}
		h := &WechatHandler{
			handler: &stubNotifyParser{
				txn: &payments.Transaction{OutTradeNo: core.String("reward-2")},
			},
			nativeSvc: cb,
			l:         logger.NewNoOpLogger(),
		}
		engine := gin.New()
		h.RegisterRoutes(engine)

		req := httptest.NewRequest(http.MethodPost, "/pay/callback", strings.NewReader(`{}`))
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.NotNil(t, cb.got)
		assert.Equal(t, "reward-2", *cb.got.OutTradeNo)
	})

	t.Run("GET is not accepted on /pay/callback", func(t *testing.T) {
		h := &WechatHandler{
			handler:   &stubNotifyParser{},
			nativeSvc: &stubCallbackHandler{},
			l:         logger.NewNoOpLogger(),
		}
		engine := gin.New()
		h.RegisterRoutes(engine)

		req := httptest.NewRequest(http.MethodGet, "/pay/callback", nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})
}
