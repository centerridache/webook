package web

import (
	"errors"
	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/errs"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/internal/service"
	ijwt "github.com/webook-project/webook/webook/internal/web/jwt"
	regexp "github.com/dlclark/regexp2"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"net/http"
	"strings"
	"time"
)

const (
	biz                      = "login"
	registerVerifiedKeyPrefix = "register:verified:"
	registerVerifiedTTL      = 10 * time.Minute
)

func registerVerifiedRedisKey(account string) string {
	return registerVerifiedKeyPrefix + account
}

var phoneSignupPattern = regexp.MustCompile(`^1[3-9]\d{9}$`, regexp.None)

// 确保 UserHandler 上实现了 handler 接口
var _ handler = &UserHandler{}

// 这个更优雅
var _ handler = (*UserHandler)(nil)

// UserHandler 我准备在它上面定义跟用户有关的路由
type UserHandler struct {
	svc         service.UserService
	codeSvc     service.CodeService
	emailExp    *regexp.Regexp
	passwordExp *regexp.Regexp
	ijwt.Handler
	cmd redis.Cmdable
}

func NewUserHandler(svc service.UserService,
	codeSvc service.CodeService, jwtHdl ijwt.Handler, rdb redis.Cmdable) *UserHandler {
	const (
		emailRegexPattern    = "^\\w+([-+.]\\w+)*@\\w+([-.]\\w+)*\\.\\w+([-.]\\w+)*$"
		passwordRegexPattern = `^(?=.*[A-Za-z])(?=.*\d)(?=.*[$@$!%*#?&])[A-Za-z\d$@$!%*#?&]{8,}$`
	)
	emailExp := regexp.MustCompile(emailRegexPattern, regexp.None)
	passwordExp := regexp.MustCompile(passwordRegexPattern, regexp.None)
	return &UserHandler{
		svc:         svc,
		emailExp:    emailExp,
		passwordExp: passwordExp,
		codeSvc:     codeSvc,
		Handler:     jwtHdl,
		cmd:         rdb,
	}
}

func (u *UserHandler) RegisterRoutesV1(ug *gin.RouterGroup) {
	ug.GET("/profile", u.Profile)
	ug.POST("/login", u.Login)
	ug.POST("/edit", u.Edit)
}

func (u *UserHandler) RegisterRoutes(server *gin.Engine) {
	ug := server.Group("/users")
	ug.GET("/profile", u.ProfileJWT)
	//ug.POST("/login", u.Login)
	ug.POST("/login", u.LoginJWT)
	ug.POST("/logout", u.LogoutJWT)
	ug.POST("/edit", u.Edit)
	// PUT "/login/sms/code" 发验证码
	// POST "/login/sms/code" 校验验证码
	// POST /sms/login/code
	// POST /code/sms
	ug.POST("/login_sms/code/send", u.SendLoginSMSCode)
	ug.POST("/login_sms", u.LoginSMS)
	ug.POST("/login_email/code/send", u.SendLoginEmailCode)
	ug.POST("/login_email", u.LoginEmail)
	ug.POST("/register/code/send", u.SendRegisterCode)
	ug.POST("/register/code/verify", u.VerifyRegisterCode)
	ug.POST("/register/complete", u.CompleteRegister)
	ug.POST("/refresh_token", u.RefreshToken)
}

// detectSignupMode 返回 (isEmail, ok)。邮箱或 11 位国内手机号合法时 ok=true。
func (u *UserHandler) detectSignupMode(account string) (isEmail bool, ok bool) {
	account = strings.TrimSpace(account)
	if account == "" {
		return false, false
	}
	okEmail, _ := u.emailExp.MatchString(account)
	if okEmail {
		return true, true
	}
	okPhone, _ := phoneSignupPattern.MatchString(account)
	if okPhone {
		return false, true
	}
	return false, false
}

// normalizeAccount 清理账号空白；若为合法邮箱则统一小写。
func (u *UserHandler) normalizeAccount(account string) (normalized string, isEmail bool, ok bool) {
	account = strings.TrimSpace(account)
	isEmail, ok = u.detectSignupMode(account)
	if !ok {
		return account, false, false
	}
	if isEmail {
		account = strings.ToLower(account)
	}
	return account, isEmail, true
}

func (u *UserHandler) SendRegisterCode(ctx *gin.Context) {
	type Req struct {
		Account string `json:"account"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	var isEmail, ok bool
	req.Account, isEmail, ok = u.normalizeAccount(req.Account)
	if !ok {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请输入有效邮箱或手机号"})
		return
	}
	err := u.codeSvc.SendRegistrationCode(ctx, req.Account, isEmail)
	switch {
	case err == nil:
		ctx.JSON(http.StatusOK, Result{Msg: "发送成功"})
	case errors.Is(err, service.ErrCodeSendTooMany):
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "发送太频繁，请稍后再试"})
	default:
		zap.L().Error("注册验证码发送失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
	}
}

func (u *UserHandler) VerifyRegisterCode(ctx *gin.Context) {
	type Req struct {
		Account string `json:"account"`
		Code    string `json:"code"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	var isEmail, ok bool
	req.Account, isEmail, ok = u.normalizeAccount(req.Account)
	req.Code = strings.TrimSpace(req.Code)
	if !ok {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请输入有效邮箱或手机号"})
		return
	}
	if u.cmd == nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	okVerify, err := u.codeSvc.VerifyRegistrationCode(ctx, req.Account, req.Code, isEmail)
	if err != nil {
		if errors.Is(err, service.ErrCodeVerifyTooManyTimes) {
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "验证过于频繁，请稍后再试"})
			return
		}
		zap.L().Error("注册验证码校验出错", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	if !okVerify {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "验证码有误"})
		return
	}
	flag := "phone"
	if isEmail {
		flag = "email"
	}
	if err := u.cmd.Set(ctx, registerVerifiedRedisKey(req.Account), flag, registerVerifiedTTL).Err(); err != nil {
		zap.L().Error("写入注册校验标记失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	ctx.JSON(http.StatusOK, Result{Msg: "验证成功，请设置密码"})
}

func (u *UserHandler) CompleteRegister(ctx *gin.Context) {
	type Req struct {
		Account         string `json:"account"`
		Password        string `json:"password"`
		ConfirmPassword string `json:"confirmPassword"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	var isEmail, ok bool
	req.Account, isEmail, ok = u.normalizeAccount(req.Account)
	if !ok {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请输入有效邮箱或手机号"})
		return
	}
	if req.Password != req.ConfirmPassword {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "两次输入的密码不一致"})
		return
	}
	okPwd, err := u.passwordExp.MatchString(req.Password)
	if err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	if !okPwd {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "密码必须大于8位，包含数字、字母和特殊字符"})
		return
	}
	if u.cmd == nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	key := registerVerifiedRedisKey(req.Account)
	flag, err := u.cmd.Get(ctx, key).Result()
	if err == redis.Nil || flag == "" {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请先完成验证码校验"})
		return
	}
	if err != nil {
		zap.L().Error("读取注册校验标记失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	wantEmail := flag == "email"
	if wantEmail != isEmail {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "账号类型与验证时不一致"})
		return
	}

	user, err := u.svc.CompleteRegistration(ctx, req.Account, isEmail, req.Password)
	if err != nil {
		if err == service.ErrUserDuplicateEmail {
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "该邮箱已注册"})
			return
		}
		zap.L().Error("完成注册失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	_ = u.cmd.Del(ctx, key)
	if err = u.SetLoginToken(ctx, user.Id); err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	ctx.JSON(http.StatusOK, Result{Msg: "注册成功"})
}

func (u *UserHandler) LogoutJWT(ctx *gin.Context) {
	err := u.ClearToken(ctx)
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "退出登录失败",
		})
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Msg: "退出登录OK",
	})
}

// RefreshToken 校验 refresh_token、比对 User-Agent 并作废旧 ssid，一次性轮换签发新的长短 Token。
func (u *UserHandler) RefreshToken(ctx *gin.Context) {
	refreshToken := u.ExtractToken(ctx)
	rc, err := u.ParseRefreshToken(refreshToken)
	if err != nil || rc.Uid == 0 {
		ctx.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if rc.UserAgent != "" && rc.UserAgent != ctx.Request.UserAgent() {
		zap.L().Warn("refresh_token User-Agent 不一致", zap.Int64("uid", rc.Uid))
		ctx.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if err = u.CheckSession(ctx, rc.Ssid); err != nil {
		ctx.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	if err = u.RotateTokens(ctx, rc.Uid, rc.Ssid); err != nil {
		zap.L().Error("轮换 JWT token 异常",
			zap.Error(err),
			zap.String("method", "UserHandler:RefreshToken"))
		ctx.AbortWithStatus(http.StatusUnauthorized)
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Msg: "刷新成功",
	})
}

func (u *UserHandler) LoginSMS(ctx *gin.Context) {
	type Req struct {
		Phone string `json:"phone"`
		Code  string `json:"code"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}

	req.Phone = strings.TrimSpace(req.Phone)
	req.Code = strings.TrimSpace(req.Code)
	// 这边，可以加上各种校验
	ok, err := u.codeSvc.Verify(ctx, biz, req.Phone, req.Code)
	if err != nil {
		if errors.Is(err, service.ErrCodeVerifyTooManyTimes) {
			ctx.JSON(http.StatusOK, Result{
				Code: 4,
				Msg:  "验证过于频繁，请稍后再试",
			})
			return
		}
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		zap.L().Error("校验验证码出错", zap.Error(err))
		return
	}
	if !ok {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "验证码有误",
		})
		return
	}

	// 我这个手机号，会不会是一个新用户呢？
	// 这样子
	user, err := u.svc.FindOrCreate(ctx, req.Phone)
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}

	if err = u.SetLoginToken(ctx, user.Id); err != nil {
		// 记录日志
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}

	ctx.JSON(http.StatusOK, Result{
		Msg: "验证码校验通过",
	})
}

func (u *UserHandler) SendLoginEmailCode(ctx *gin.Context) {
	type Req struct {
		Email string `json:"email"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请输入邮箱"})
		return
	}
	okEmail, err := u.emailExp.MatchString(req.Email)
	if err != nil || !okEmail {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "邮箱格式不正确"})
		return
	}
	_, err = u.svc.FindByEmail(ctx.Request.Context(), req.Email)
	if errors.Is(err, repository.ErrUserNotFound) {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "该邮箱尚未注册"})
		return
	}
	if err != nil {
		zap.L().Error("查询邮箱用户失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	switch err := u.codeSvc.SendLoginEmailCode(ctx.Request.Context(), req.Email); {
	case err == nil:
		ctx.JSON(http.StatusOK, Result{Msg: "发送成功"})
	case errors.Is(err, service.ErrCodeSendTooMany):
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "发送太频繁，请稍后再试"})
	default:
		zap.L().Error("发送邮箱登录验证码失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
	}
}

func (u *UserHandler) LoginEmail(ctx *gin.Context) {
	type Req struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Code = strings.TrimSpace(req.Code)
	if req.Email == "" || req.Code == "" {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "请输入邮箱和验证码"})
		return
	}
	ok, err := u.codeSvc.VerifyLoginEmailCode(ctx.Request.Context(), req.Email, req.Code)
	if err != nil {
		if errors.Is(err, service.ErrCodeVerifyTooManyTimes) {
			ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "验证过于频繁，请稍后再试"})
			return
		}
		zap.L().Error("校验邮箱登录验证码失败", zap.Error(err))
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	if !ok {
		ctx.JSON(http.StatusOK, Result{Code: 4, Msg: "验证码有误"})
		return
	}
	user, err := u.svc.FindByEmail(ctx.Request.Context(), req.Email)
	if err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	if err = u.SetLoginToken(ctx, user.Id); err != nil {
		ctx.JSON(http.StatusOK, Result{Code: 5, Msg: "系统错误"})
		return
	}
	ctx.JSON(http.StatusOK, Result{Msg: "验证码校验通过"})
}

func (u *UserHandler) SendLoginSMSCode(ctx *gin.Context) {
	type Req struct {
		Phone string `json:"phone"`
	}
	var req Req
	if err := ctx.Bind(&req); err != nil {
		return
	}
	req.Phone = strings.TrimSpace(req.Phone)
	okPhone, matchErr := phoneSignupPattern.MatchString(req.Phone)
	if matchErr != nil || !okPhone {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "请输入有效手机号",
		})
		return
	}
	err := u.codeSvc.Send(ctx, biz, req.Phone)
	switch {
	case err == nil:
		ctx.JSON(http.StatusOK, Result{
			Msg: "发送成功",
		})
	case errors.Is(err, service.ErrCodeSendTooMany):
		zap.L().Warn("短信发送太频繁",
			zap.Error(err))
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "发送太频繁，请稍后再试",
		})
	default:
		zap.L().Error("短信发送失败",
			zap.Error(err))
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
	}
}

func (u *UserHandler) SignUp(ctx *gin.Context) {
	type SignUpReq struct {
		Email           string `json:"email"`
		ConfirmPassword string `json:"confirmPassword"`
		Password        string `json:"password"`
	}

	var req SignUpReq
	// Bind 方法会根据 Content-Type 来解析你的数据到 req 里面
	// 解析错了，就会直接写回一个 400 的错误
	if err := ctx.Bind(&req); err != nil {
		return
	}

	ok, err := u.emailExp.MatchString(req.Email)
	if err != nil {
		ctx.String(http.StatusOK, "系统错误")
		return
	}
	if !ok {
		ctx.String(http.StatusOK, "你的邮箱格式不对")
		return
	}
	if req.ConfirmPassword != req.Password {
		ctx.String(http.StatusOK, "两次输入的密码不一致")
		return
	}
	ok, err = u.passwordExp.MatchString(req.Password)
	if err != nil {
		// 记录日志
		ctx.String(http.StatusOK, "系统错误")
		return
	}
	if !ok {
		ctx.String(http.StatusOK, "密码必须大于8位，包含数字、特殊字符")
		return
	}

	// 调用一下 svc 的方法
	err = u.svc.SignUp(ctx.Request.Context(), domain.User{
		Email:    req.Email,
		Password: req.Password,
	})
	if err == service.ErrUserDuplicateEmail {
		// 这是复用
		span := trace.SpanFromContext(ctx.Request.Context())
		span.AddEvent("邮件冲突")
		ctx.String(http.StatusOK, "邮箱冲突")
		return
	}
	if err != nil {
		ctx.String(http.StatusOK, "系统异常")
		return
	}

	ctx.String(http.StatusOK, "注册成功")
}

func (u *UserHandler) LoginJWT(ctx *gin.Context) {
	type LoginReq struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	var req LoginReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	user, err := u.svc.Login(ctx, req.Email, req.Password)
	if err == service.ErrInvalidUserOrPassword {
		ctx.String(http.StatusOK, "用户名或密码不对")
		return
	}
	if err != nil {
		ctx.String(http.StatusOK, "系统错误")
		return
	}

	if err = u.SetLoginToken(ctx, user.Id); err != nil {
		ctx.String(http.StatusOK, "系统错误")
		return
	}

	ctx.String(http.StatusOK, "登录成功")
	return
}

func (u *UserHandler) Login(ctx *gin.Context) {
	type LoginReq struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}

	var req LoginReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	user, err := u.svc.Login(ctx, req.Email, req.Password)
	if err == service.ErrInvalidUserOrPassword {
		ctx.JSON(http.StatusOK, Result{
			Code: errs.UserInvalidOrPassword,
			Msg:  "用户不存在或者密码错误",
		})
		return
	}
	if err != nil {
		ctx.String(http.StatusOK, "系统错误")
		return
	}

	// 步骤2
	// 在这里登录成功了
	// 设置 session
	sess := sessions.Default(ctx)
	// 我可以随便设置值了
	// 你要放在 session 里面的值
	sess.Set("userId", user.Id)
	sess.Options(sessions.Options{
		Secure:   true,
		HttpOnly: true,
		// 一分钟过期
		MaxAge: 60,
	})
	sess.Save()
	ctx.String(http.StatusOK, "登录成功")
	return
}

//func (u *UserHandler) Do(fn func(ctx *gin.Context) (any, error)) {
//	data, err := fn(ctx)
//	if err != nil {
// 在这里打日志
//	}
//}

func (u *UserHandler) Logout(ctx *gin.Context) {
	sess := sessions.Default(ctx)
	// 我可以随便设置值了
	// 你要放在 session 里面的值
	sess.Options(sessions.Options{
		//Secure: true,
		//HttpOnly: true,
		MaxAge: -1,
	})
	sess.Save()
	ctx.String(http.StatusOK, "退出登录成功")
}

func (u *UserHandler) Edit(ctx *gin.Context) {
	type EditReq struct {
		Nickname string `json:"nickname"`
		Birthday string `json:"birthday"`
		AboutMe  string `json:"aboutMe"`
	}
	var req EditReq
	if err := ctx.Bind(&req); err != nil {
		return
	}
	c, ok := ctx.Get("users")
	if !ok {
		ctx.JSON(http.StatusUnauthorized, Result{
			Code: 4,
			Msg:  "未登录",
		})
		return
	}
	claims, ok := c.(ijwt.UserClaims)
	if !ok {
		ctx.JSON(http.StatusUnauthorized, Result{
			Code: 4,
			Msg:  "未登录",
		})
		return
	}
	if len(req.Nickname) > 100 || len(req.AboutMe) > 200 {
		ctx.JSON(http.StatusOK, Result{
			Code: 4,
			Msg:  "输入有误",
		})
		return
	}
	var birthday time.Time
	if strings.TrimSpace(req.Birthday) != "" {
		bd, err := time.ParseInLocation("2006-01-02", req.Birthday, time.Local)
		if err != nil {
			ctx.JSON(http.StatusOK, Result{
				Code: 4,
				Msg:  "生日格式错误",
			})
			return
		}
		birthday = bd
	}
	err := u.svc.Edit(ctx, domain.User{
		Id:       claims.Id,
		Nickname: req.Nickname,
		AboutMe:  req.AboutMe,
		Birthday: birthday,
	})
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}
	ctx.JSON(http.StatusOK, Result{
		Msg: "OK",
	})
}

func (u *UserHandler) ProfileJWT(ctx *gin.Context) {
	c, _ := ctx.Get("users")
	// 你可以断定，必然有 claims
	//if !ok {
	//	// 你可以考虑监控住这里
	//	ctx.String(http.StatusOK, "系统错误")
	//	return
	//}
	// ok 代表是不是 *UserClaims
	claims, ok := c.(ijwt.UserClaims)
	if !ok {
		// 你可以考虑监控住这里
		ctx.String(http.StatusOK, "系统错误")
		return
	}
	user, err := u.svc.Profile(ctx, claims.Id)
	if err != nil {
		ctx.JSON(http.StatusOK, Result{
			Code: 5,
			Msg:  "系统错误",
		})
		return
	}
	birthday := ""
	if !user.Birthday.IsZero() {
		birthday = user.Birthday.Format("2006-01-02")
	}
	ctx.JSON(http.StatusOK, Result{
		Data: map[string]any{
			"id":       user.Id,
			"email":    user.Email,
			"phone":    user.Phone,
			"nickname": user.Nickname,
			"birthday": birthday,
			"aboutMe":  user.AboutMe,
		},
	})
}

func (u *UserHandler) Profile(ctx *gin.Context) {
	ctx.String(http.StatusOK, "这是你的 Profile")
}
