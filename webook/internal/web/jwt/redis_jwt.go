package jwt

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/spf13/viper"
)

const (
	defaultDevAtKey = "webook-dev-only-access-secret-change-in-prod-32b"
	defaultDevRtKey = "webook-dev-only-refresh-secret-change-in-prod-32"
)

type RedisJWTHandler struct {
	atKey      []byte
	rtKey      []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	cmd        redis.Cmdable
}

func NewRedisJWTHandler(cmd redis.Cmdable) Handler {
	atSecret := resolveSecret("WEBOOK_JWT_AT_KEY", "jwt.access_secret", defaultDevAtKey)
	rtSecret := resolveSecret("WEBOOK_JWT_RT_KEY", "jwt.refresh_secret", defaultDevRtKey)

	accessMin := viper.GetInt("jwt.access_ttl_minutes")
	if accessMin <= 0 {
		accessMin = 30 // 默认短 token 30 分钟
	}
	refreshHours := viper.GetInt("jwt.refresh_ttl_hours")
	if refreshHours <= 0 {
		refreshHours = 24 * 7 // 默认长 token 7 天
	}

	return &RedisJWTHandler{
		atKey:      []byte(atSecret),
		rtKey:      []byte(rtSecret),
		accessTTL:  time.Duration(accessMin) * time.Minute,
		refreshTTL: time.Duration(refreshHours) * time.Hour,
		cmd:        cmd,
	}
}

func resolveSecret(envKey, viperKey, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(envKey)); v != "" {
		return v
	}
	if v := strings.TrimSpace(viper.GetString(viperKey)); v != "" {
		return v
	}
	if strings.EqualFold(strings.TrimSpace(viper.GetString("app.env")), "prod") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("WEBOOK_ENV")), "prod") {
		panic(fmt.Sprintf("生产环境未配置 JWT 密钥，必须设置环境变量 %s 或配置项 %s", envKey, viperKey))
	}
	return fallback
}

func (h *RedisJWTHandler) CheckSession(ctx *gin.Context, ssid string) error {
	if ssid == "" {
		return errors.New("empty session id")
	}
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

func (h *RedisJWTHandler) ExtractToken(ctx *gin.Context) string {
	tokenHeader := ctx.Request.Header.Get("Authorization")
	segs := strings.SplitN(strings.TrimSpace(tokenHeader), " ", 2)
	if len(segs) != 2 || !strings.EqualFold(segs[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(segs[1])
}

func (h *RedisJWTHandler) ParseAccessToken(tokenStr string) (UserClaims, error) {
	var claims UserClaims
	if tokenStr == "" {
		return claims, errors.New("empty access token")
	}
	token, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return h.atKey, nil
	})
	if err != nil || token == nil || !token.Valid {
		return claims, errors.New("invalid access token")
	}
	return claims, nil
}

func (h *RedisJWTHandler) ParseRefreshToken(tokenStr string) (RefreshClaims, error) {
	var claims RefreshClaims
	if tokenStr == "" {
		return claims, errors.New("empty refresh token")
	}
	token, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return h.rtKey, nil
	})
	if err != nil || token == nil || !token.Valid {
		return claims, errors.New("invalid refresh token")
	}
	return claims, nil
}

func (h *RedisJWTHandler) SetLoginToken(ctx *gin.Context, uid int64) error {
	ssid := uuid.New().String()
	if err := h.SetJWTToken(ctx, uid, ssid); err != nil {
		return err
	}
	return h.setRefreshToken(ctx, uid, ssid)
}

// RotateTokens 刷新时原子将旧 ssid 写入吊销名单（SetNX 防并发双签发）并签发全新长短 Token，实现 refresh_token 一次性轮换。
func (h *RedisJWTHandler) RotateTokens(ctx *gin.Context, uid int64, oldSsid string) error {
	if oldSsid == "" {
		return errors.New("empty session id")
	}
	if h.cmd != nil {
		ok, err := h.cmd.SetNX(ctx, fmt.Sprintf("users:ssid:%s", oldSsid), "rotated", h.refreshTTL).Result()
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("session 已经无效或已被刷新")
		}
	}
	return h.SetLoginToken(ctx, uid)
}

func (h *RedisJWTHandler) ClearToken(ctx *gin.Context) error {
	ctx.Header("x-jwt-token", "")
	ctx.Header("x-refresh-token", "")

	c, ok := ctx.Get("users")
	if !ok {
		return fmt.Errorf("missing user claims in context")
	}
	claims, ok := c.(UserClaims)
	if !ok {
		return fmt.Errorf("invalid user claims type in context")
	}
	return h.cmd.Set(ctx, fmt.Sprintf("users:ssid:%s", claims.Ssid),
		"logout", h.refreshTTL).Err()
}

func (h *RedisJWTHandler) setRefreshToken(ctx *gin.Context, uid int64, ssid string) error {
	claims := RefreshClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(h.refreshTTL)),
		},
		Uid:       uid,
		Ssid:      ssid,
		UserAgent: ctx.Request.UserAgent(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	tokenStr, err := token.SignedString(h.rtKey)
	if err != nil {
		return err
	}
	ctx.Header("x-refresh-token", tokenStr)
	return nil
}

func (h *RedisJWTHandler) SetJWTToken(ctx *gin.Context, uid int64, ssid string) error {
	claims := UserClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(h.accessTTL)),
		},
		Id:        uid,
		UserAgent: ctx.Request.UserAgent(),
		Ssid:      ssid,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS512, claims)
	tokenStr, err := token.SignedString(h.atKey)
	if err != nil {
		return err
	}
	ctx.Header("x-jwt-token", tokenStr)
	return nil
}
