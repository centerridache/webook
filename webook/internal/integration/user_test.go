package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/webook-project/webook/webook/internal/integration/startup"
	"github.com/webook-project/webook/webook/internal/web"
	"github.com/webook-project/webook/webook/ioc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserHandler_SendLoginSMSCode(t *testing.T) {
	server := startup.InitWebServer()
	rdb := ioc.InitRedis()
	testCases := []struct {
		name string
		// 准备数据
		before func(t *testing.T)
		// 验证数据
		after func(t *testing.T)

		reqBody string

		wantCode int
		wantBody web.Result
	}{
		{
			name: "发送成功",
			before: func(t *testing.T) {
				// 不需要，redis里面什么也没有
			},
			after: func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				val, err := rdb.GetDel(ctx, "phone_code:login:13800000000").Result()
				require.NoError(t, err)
				// 本地通道为 6 位数字；启用阿里云短信认证时为占位符 _dypns_
				assert.True(t, len(val) == 6 || val == "_dypns_")
			},
			reqBody: `
{
	"phone": "13800000000"
}
`,
			wantCode: 200,
			wantBody: web.Result{
				Msg: "发送成功",
			},
		},
		{
			name: "发送太频繁",
			before: func(t *testing.T) {
				// 先插入一条验证码
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, err := rdb.Set(ctx, "phone_code:login:13800000000",
					"123456", time.Minute*9+time.Second*30).Result()
				assert.NoError(t, err)
			},
			after: func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				val, err := rdb.Set(ctx, "phone_code:login:13800000000",
					"123456", time.Minute*9+time.Second*30).Result()
				assert.NoError(t, err)
				require.Equal(t, "123456", val)
				// 验证短信验证码的长度为6
			},
			reqBody: `
{
	"phone": "13800000000"
}
`,
			wantCode: 200,
			wantBody: web.Result{
				Msg: "发送太频繁，请稍后重试",
			},
		},
		{
			name: "系统错误",
			before: func(t *testing.T) {
				// 先插入一条验证码，但是没有过期时间
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_, err := rdb.Set(ctx, "phone_code:login:13800000000",
					"123456", 0).Result()
				assert.NoError(t, err)
			},
			after: func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				val, err := rdb.GetDel(ctx, "phone_code:login:13800000000").Result()
				assert.NoError(t, err)
				require.Equal(t, "123456", val)
				// 验证短信验证码的长度为6
			},
			reqBody: `
{
	"phone": "13800000000"
}
`,
			wantCode: 200,
			wantBody: web.Result{
				Code: 5,
				Msg:  "系统错误",
			},
		},
		{
			name: "手机号码为空",
			before: func(t *testing.T) {
			},
			after: func(t *testing.T) {
			},
			reqBody: `
{
	"phone": ""
}
`,
			wantCode: 200,
			wantBody: web.Result{
				Code: 4,
				Msg:  "手机号码格式错误",
			},
		},
		{
			name: "数据格式错误",
			before: func(t *testing.T) {
			},
			after: func(t *testing.T) {
			},
			reqBody: `
{
	"phone": 
}
`,
			wantCode: 400,
			//wantBody: web.Result{
			//	Code: 4,
			//	Msg:  "手机号码格式错误",
			//},
		},
	}
	for _, tt := range testCases {
		t.Run(tt.name, func(t *testing.T) {
			tt.before(t)
			req, err := http.NewRequest(http.MethodPost,
				"/users/login_sms/code/send",
				bytes.NewBuffer([]byte(tt.reqBody)))
			require.NoError(t, err)

			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			server.ServeHTTP(resp, req)

			assert.Equal(t, tt.wantCode, resp.Code)
			if resp.Code != http.StatusOK {
				return
			}
			var webRes web.Result
			err = json.NewDecoder(resp.Body).Decode(&webRes)
			assert.Equal(t, tt.wantBody, webRes)
			require.NoError(t, err)
			tt.after(t)
		})
	}
}
