package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/mock/gomock"
)

func TestArticleHandler_Publish(t *testing.T) {
	testCases := []struct {
		name     string
		mock     func(ctrl *gomock.Controller) service.ArticleService
		reqBody  string
		wantCode int
		wantRes  Result
	}{
		{
			name: "新建并发表",
			mock: func(ctrl *gomock.Controller) service.ArticleService {
				svc := service.NewMockArticleService(ctrl)
				svc.EXPECT().Publish(gomock.Any(), domain.Article{
					Title:   "新的文章",
					Content: "新的内容",
					Author: domain.Author{
						Id: 1,
					},
				}).Return(int64(1), nil)
				return svc
			},
			reqBody: `{
				"id": 0,
				"title": "新的文章",
				"content": "新的内容"
			}`,
			wantCode: http.StatusOK,
			wantRes: Result{
				Data: float64(1),
			},
		},
		{
			name: "publish 失败",
			mock: func(ctrl *gomock.Controller) service.ArticleService {
				svc := service.NewMockArticleService(ctrl)
				svc.EXPECT().Publish(gomock.Any(), domain.Article{
					Title:   "新的文章",
					Content: "新的内容",
					Author: domain.Author{
						Id: 1,
					},
				}).Return(int64(0), errors.New("publish error"))
				return svc
			},
			reqBody: `{
				"id": 0,
				"title": "新的文章",
				"content": "新的内容"
			}`,
			wantCode: http.StatusOK,
			wantRes: Result{
				Code: 5,
				Msg:  "系统错误",
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			server := gin.Default()
			// 与 login_jwt 中间件保持一致：键为 "users"，值为 ijwt.UserClaims
			server.Use(func(ctx *gin.Context) {
				ctx.Set("users", ijwt.UserClaims{
					Id: 1,
				})
			})
			h := NewArticleHandler(tc.mock(ctrl), nil, &logger.NopLogger{}, nil, nil, nil)
			h.RegisterRoutes(server)
			req, err := http.NewRequest(http.MethodPost,
				"/articles/publish", bytes.NewBuffer([]byte(tc.reqBody)))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp := httptest.NewRecorder()
			server.ServeHTTP(resp, req)
			assert.Equal(t, tc.wantCode, resp.Code)
			if resp.Code != http.StatusOK {
				return
			}
			var webRes Result
			err = json.NewDecoder(resp.Body).Decode(&webRes)
			require.NoError(t, err)
			assert.Equal(t, tc.wantRes, webRes)
		})
	}
}
