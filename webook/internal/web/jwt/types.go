package jwt

import (
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type Handler interface {
	ExtractToken(ctx *gin.Context) string
	SetLoginToken(ctx *gin.Context, uid int64) error
	SetJWTToken(ctx *gin.Context, uid int64, ssid string) error
	RotateTokens(ctx *gin.Context, uid int64, oldSsid string) error
	ParseAccessToken(tokenStr string) (UserClaims, error)
	ParseRefreshToken(tokenStr string) (RefreshClaims, error)
	ClearToken(ctx *gin.Context) error
	CheckSession(ctx *gin.Context, ssid string) error
}

type RefreshClaims struct {
	Uid       int64
	Ssid      string
	UserAgent string
	jwt.RegisteredClaims
}

type UserClaims struct {
	jwt.RegisteredClaims
	Id        int64
	Ssid      string
	UserAgent string
	VIP       bool
}
