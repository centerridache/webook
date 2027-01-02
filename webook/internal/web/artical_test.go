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

func TestArticleHandler_List_ClampsPagination(t *testing.T) {
	gin.SetMode(gin.TestMode)
	testCases := []struct {
		name       string
		body       string
		wantOffset int
		wantLimit  int
	}{
		{name: "负偏移和0条数归默认", body: `{"offset":-10,"limit":0}`, wantOffset: 0, wantLimit: 20},
		{name: "超大limit截断到100", body: `{"offset":5,"limit":9999}`, wantOffset: 5, wantLimit: 100},
		{name: "正常分页原样透传", body: `{"offset":10,"limit":30}`, wantOffset: 10, wantLimit: 30},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			defer ctrl.Finish()

			svc := service.NewMockArticleService(ctrl)
			svc.EXPECT().List(gomock.Any(), int64(1), tc.wantOffset, tc.wantLimit).
				Return([]domain.Article{}, nil)

			server := gin.New()
			server.Use(func(ctx *gin.Context) {
				ctx.Set("users", ijwt.UserClaims{Id: 1})
			})
			h := NewArticleHandler(svc, nil, &logger.NopLogger{}, nil, nil, nil)
			h.RegisterRoutes(server)

			req := httptest.NewRequest(http.MethodPost, "/articles/list", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			server.ServeHTTP(resp, req)
			assert.Equal(t, http.StatusOK, resp.Code)
		})
	}
}
