package jwt

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var (
	AtKey = []byte("TtJfNSDtxB3X8uNU6MtVQaFjuzvBtup5")
	RtKey = []byte("TtJfNSDtxB3X8xNU6MtVQaajuzvBtup5")
)

type RedisJWTHandler struct {
	// access_token key
	atKey []byte
	// refresh_token key
	rtKey []byte
	cmd   redis.Cmdable
}

func (h *RedisJWTHandler) CheckSession(ctx *gin.Context, ssid string) error {
	val, err := h.cmd.Exists(ctx, fmt.Sprintf("users:ssid:%s", ssid)).Result()
	switch err {
	case redis.Nil:
		return nil
	case nil:
		if val == 0 {
			return nil
		}
		return errors.New("session 已经无效了")
	default:
		return err
	}
}

func NewRedisJWTHandler(cmd redis.Cmdable) Handler {
	return &RedisJWTHandler{
		cmd: cmd,
	}
}
func (h RedisJWTHandler) ExtractToken(ctx *gin.Context) string {
	// 使用 JWT 进行校验
	tokenHeader := ctx.Request.Header.Get("Authorization")
	segs := strings.Split(tokenHeader, " ")
	if len(segs) != 2 {
		return ""
	}
	return segs[1]
}

func (h RedisJWTHandler) SetLoginToken(ctx *gin.Context, uid int64) error {
	ssid := uuid.New().String()
	err := h.SetJWTToken(ctx, uid, ssid)
	if err != nil {
		return err
	}
	err = h.setRefreshToken(ctx, uid, ssid)
	return err
}

func (h RedisJWTHandler) ClearToken(ctx *gin.Context) error {
	ctx.Header("x-jwt-token", "")
	ctx.Header("x-refresh-token", "")

	// 与 middleware/login_jwt.go 一致：键为 "users"，值为 UserClaims（值类型，非指针）
	c, ok := ctx.Get("users")
	if !ok {
		ctx.String(http.StatusOK, "系统错误")
		return fmt.Errorf("missing user claims in context")
	}
	claims, ok := c.(UserClaims)
	if !ok {
		ctx.String(http.StatusOK, "系统错误")
		return fmt.Errorf("invalid user claims type in context")
	}
	err := h.cmd.Set(ctx, fmt.Sprintf("users:ssid:%s", claims.Ssid),
		"", time.Hour*24*7).Err()
	return err
}

func (h RedisJWTHandler) CheckToken(ctx *gin.Context, ssid string) error {
	val, err := h.cmd.Exists(ctx, fmt.Sprintf("users:ssid:%s", ssid)).Result()
	switch err {
	case redis.Nil:
		return nil
	case nil:
		if val == 0 {
			return nil
		}
		return errors.New("token无效")
	default:
		return err
	}
}

func (h RedisJWTHandler) setRefreshToken(ctx *gin.Context,
	uid int64, ssid string) error {
	claims := RefreshClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute * 30)), // 测试用

		},
		Uid:  uid,
		Ssid: ssid,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	tokenStr, err := token.SignedString(RtKey)

	if err != nil {
		ctx.String(http.StatusInternalServerError, "系统错误")
		return err
	}
	// 将token设置到响应头中
	ctx.Header("x-refresh-token", tokenStr)
	return nil
}

func (h RedisJWTHandler) SetJWTToken(ctx *gin.Context, uid int64, ssid string) error {
	claims := UserClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour * 24 * 7)),
		},
		Id:        uid,
		UserAgent: ctx.Request.UserAgent(),
		Ssid:      ssid,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	tokenStr, err := token.SignedString(AtKey)

	if err != nil {
		ctx.String(http.StatusInternalServerError, "系统错误")
		return err
	}
	// 将token设置到响应头中
	ctx.Header("x-jwt-token", tokenStr)
	return nil
}
