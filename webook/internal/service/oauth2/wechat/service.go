package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/pkg/logger"
)

const (
	defaultDevRedirectURI  = "https://meoying.com/oauth/wechat/callback"
	defaultTokenBaseURL    = "https://api.weixin.qq.com/sns/oauth2/access_token"
	maxWechatRespBodyBytes = 1 << 20
)

type Service interface {
	AuthURL(ctx context.Context, state string) (string, error)
	VerifyCode(ctx context.Context, code string) (domain.WeChatInfo, error)
}

type service struct {
	appId        string
	appSecret    string
	redirectURI  string
	tokenBaseURL string
	client       *http.Client
	l            logger.LoggerV1
}

func resolveRedirectURI() string {
	if v := strings.TrimSpace(os.Getenv("WECHAT_REDIRECT_URI")); v != "" {
		return v
	}
	if v := strings.TrimSpace(viper.GetString("oauth2.wechat.redirect_uri")); v != "" {
		return v
	}
	return defaultDevRedirectURI
}

// 不偷懒的写法
func NewServiceV1(appId string, appSecret string, client *http.Client) Service {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &service{
		appId:        appId,
		appSecret:    appSecret,
		redirectURI:  resolveRedirectURI(),
		tokenBaseURL: defaultTokenBaseURL,
		client:       client,
	}
}

func NewService(appId string, appSecret string, l logger.LoggerV1) Service {
	return &service{
		appId:        appId,
		appSecret:    appSecret,
		redirectURI:  resolveRedirectURI(),
		tokenBaseURL: defaultTokenBaseURL,
		client:       &http.Client{Timeout: 5 * time.Second},
		l:            l,
	}
}

func (s *service) VerifyCode(ctx context.Context, code string) (domain.WeChatInfo, error) {
	params := url.Values{}
	params.Set("appid", s.appId)
	params.Set("secret", s.appSecret)
	params.Set("code", code)
	params.Set("grant_type", "authorization_code")

	baseURL := s.tokenBaseURL
	if baseURL == "" {
		baseURL = defaultTokenBaseURL
	}
	target := baseURL + "?" + params.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return domain.WeChatInfo{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return domain.WeChatInfo{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return domain.WeChatInfo{}, fmt.Errorf("微信接口响应状态异常: %d", resp.StatusCode)
	}

	decoder := json.NewDecoder(io.LimitReader(resp.Body, maxWechatRespBodyBytes))
	var res Result
	err = decoder.Decode(&res)
	if err != nil {
		return domain.WeChatInfo{}, err
	}
	if res.ErrCode != 0 {
		return domain.WeChatInfo{}, fmt.Errorf("微信返回错误：%s", res.ErrMsg)
	}
	if strings.TrimSpace(res.Openid) == "" {
		return domain.WeChatInfo{}, errors.New("微信返回空的 openid")
	}

	return domain.WeChatInfo{
		OpenID:  res.Openid,
		UnionID: res.UnionId,
	}, nil
}

func (s *service) AuthURL(ctx context.Context, state string) (string, error) {
	params := url.Values{}
	params.Set("appid", s.appId)
	params.Set("redirect_uri", s.redirectURI)
	params.Set("response_type", "code")
	params.Set("scope", "snsapi_login")
	params.Set("state", state)
	return "https://open.weixin.qq.com/connect/qrconnect?" + params.Encode() + "#wechat_redirect", nil
}

type Result struct {
	ErrCode int64  `json:"errcode"`
	ErrMsg  string `json:"errmsg"`

	AccessToken  string `json:"access_token"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`

	Openid  string `json:"openid"`
	Scope   string `json:"scope"`
	UnionId string `json:"unionid"`
}
