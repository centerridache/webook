package service

import (
	"context"
	"errors"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	userevt "github.com/webook-project/webook/webook/internal/events/user"
	"github.com/webook-project/webook/webook/internal/repository"
	"github.com/webook-project/webook/webook/pkg/logger"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserDuplicateEmail    = repository.ErrUserDuplicateEmail
	ErrInvalidUserOrPassword = errors.New("账号/邮箱或密码错误")
)

type UserService interface {
	SignUp(ctx context.Context,
		u domain.User) error
	Login(ctx context.Context, email string, password string) (domain.User, error)
	// FindByEmail 按邮箱查询用户（不存在返回 repository.ErrUserNotFound）。
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	Edit(ctx context.Context, u domain.User) error
	FindOrCreate(ctx context.Context,
		phone string) (domain.User, error)
	FindOrCreateByWechat(ctx context.Context, wechatInfo domain.WeChatInfo) (domain.User, error)
	Profile(ctx context.Context, id int64) (domain.User, error)
	// CompleteRegistration 在验证码已通过且 Redis 已标记后调用：写入或更新密码并返回用户（含 Id）。
	CompleteRegistration(ctx context.Context, account string, isEmail bool, password string) (domain.User, error)
}

type UserServiceStruct struct {
	repo               repository.UserRepository
	l                  logger.LoggerV1
	searchSyncProducer userevt.Producer
}

// SetSearchSyncProducer 注入可选的用户搜索索引同步事件生产者（保持构造函数向后兼容）。
func (svc *UserServiceStruct) SetSearchSyncProducer(p userevt.Producer) {
	svc.searchSyncProducer = p
}

func (svc *UserServiceStruct) emitUserSyncAsync(ctx context.Context, u domain.User, hydrateByID bool) {
	if svc.searchSyncProducer == nil {
		return
	}
	baseCtx := context.Background()
	if ctx != nil {
		baseCtx = context.WithoutCancel(ctx)
	}
	go func(user domain.User) {
		syncCtx, cancel := context.WithTimeout(baseCtx, 3*time.Second)
		defer cancel()

		if user.Id <= 0 && svc.repo != nil {
			if user.Email != "" {
				if found, err := svc.repo.FindByEmail(syncCtx, user.Email); err == nil && found.Id > 0 {
					user = found
				}
			} else if user.Phone != "" {
				if found, err := svc.repo.FindByPhone(syncCtx, user.Phone); err == nil && found.Id > 0 {
					user = found
				}
			}
		} else if hydrateByID && user.Id > 0 && svc.repo != nil && (user.Email == "" || user.Phone == "") {
			if found, err := svc.repo.FindById(syncCtx, user.Id); err == nil && found.Id > 0 {
				if user.Nickname != "" {
					found.Nickname = user.Nickname
				}
				user = found
			}
		}

		if user.Id <= 0 {
			return
		}
		if err := svc.searchSyncProducer.ProduceSyncUserEvent(syncCtx, userevt.SyncUserEvent{
			Id:       user.Id,
			Email:    user.Email,
			Phone:    user.Phone,
			Nickname: user.Nickname,
		}); err != nil && svc.l != nil {
			svc.l.Error("同步用户搜索索引事件失败",
				logger.Int64("uid", user.Id),
				logger.Error(err))
		}
	}(u)
}

func NewUserService(repo repository.UserRepository, l logger.LoggerV1) UserService {
	return &UserServiceStruct{
		repo: repo,
		l:    l,
	}
}

func NewUserServiceV1(repo repository.UserRepository, l *zap.Logger) UserService {
	return &UserServiceStruct{
		repo: repo,
		// 预留修改的空间
		//logger: zap.L(),
	}
}

// SignUp 注册用户
func (svc *UserServiceStruct) SignUp(ctx context.Context,
	u domain.User) error {
	// 加密密码
	hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hash)
	//err = svc.repo.Create(ctx, u)
	//if err != nil {
	//	return err
	//}
	// 存入redis缓存，redis不知道怎么存u，所以先将u转换为json字符串
	// redis 不能传自定义的结构体，普通的数据类型可以

	if err = svc.repo.Create(ctx, u); err != nil {
		return err
	}
	svc.emitUserSyncAsync(ctx, u, false)
	return nil

}

// Login 登录用户
func (svc *UserServiceStruct) Login(ctx context.Context, email string, password string) (domain.User, error) {
	u, err := svc.repo.FindByEmail(ctx, email)
	// 检查用户是否存在
	if errors.Is(err, repository.ErrUserNotFound) {
		return domain.User{}, ErrInvalidUserOrPassword
	}
	if err != nil {
		return domain.User{}, err
	}
	// 校验密码
	err = bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password))
	if err != nil {
		return domain.User{}, ErrInvalidUserOrPassword
	}
	return u, nil
}

func (svc *UserServiceStruct) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	return svc.repo.FindByEmail(ctx, email)
}

func (svc *UserServiceStruct) Edit(ctx context.Context, u domain.User) error {
	if err := svc.repo.UpdateById(ctx, u); err != nil {
		return err
	}
	svc.emitUserSyncAsync(ctx, u, true)
	return nil
}

func (svc *UserServiceStruct) FindOrCreate(ctx context.Context,
	phone string) (domain.User, error) {
	// 先根据手机号查询用户是否存在
	u, err := svc.repo.FindByPhone(ctx, phone)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, repository.ErrUserNotFound) {
		return domain.User{}, err
	}
	// 需要将 phone 脱敏之后打出来
	//zap.L().Info("根据手机号查询用户失败，用户不存在，创建新用户",
	//	zap.String("phone", phone))
	//
	//svc.logger.Info("用户未注册", zap.String("phone", phone))
	svc.l.Info("用户未注册", logger.String("phone", phone))

	// 如果用户不存在，创建新用户
	u = domain.User{
		Phone: phone,
	}
	// 所谓的慢路径
	// 你是不是可以说，在降级、限流、熔断的时候，就禁止注册
	if ctx.Value("limited") == "true" {
		return domain.User{}, errors.New("触发限流，禁用注册")
	}
	err = svc.repo.Create(ctx, u)
	if err != nil {
		return u, err
	}
	// 这个u没有Id，因为是根据手机号查询的，所以没有Id
	// 这里需要从数据库中查询用户，才能获取到Id

	// TODO 这里会遇到主从延迟的问题
	created, err := svc.repo.FindByPhone(ctx, phone)
	if err != nil {
		return created, err
	}
	svc.emitUserSyncAsync(ctx, created, false)
	return created, nil

}

func (svc *UserServiceStruct) Profile(ctx context.Context, id int64) (domain.User, error) {
	// 从数据库中查询用户
	u, err := svc.repo.FindById(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	return u, nil

}

func (svc *UserServiceStruct) CompleteRegistration(ctx context.Context, account string, isEmail bool, password string) (domain.User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return domain.User{}, err
	}
	hashStr := string(hash)

	if isEmail {
		_, err = svc.repo.FindByEmail(ctx, account)
		if err == nil {
			return domain.User{}, ErrUserDuplicateEmail
		}
		if !errors.Is(err, repository.ErrUserNotFound) {
			return domain.User{}, err
		}
		u := domain.User{Email: account, Password: hashStr}
		if err := svc.repo.Create(ctx, u); err != nil {
			return domain.User{}, err
		}
		created, err := svc.repo.FindByEmail(ctx, account)
		if err != nil {
			return created, err
		}
		svc.emitUserSyncAsync(ctx, created, false)
		return created, nil
	}

	u, err := svc.repo.FindByPhone(ctx, account)
	if errors.Is(err, repository.ErrUserNotFound) {
		nu := domain.User{Phone: account, Password: hashStr}
		if err := svc.repo.Create(ctx, nu); err != nil {
			return domain.User{}, err
		}
		created, err := svc.repo.FindByPhone(ctx, account)
		if err != nil {
			return created, err
		}
		svc.emitUserSyncAsync(ctx, created, false)
		return created, nil
	}
	if err != nil {
		return domain.User{}, err
	}
	if err := svc.repo.UpdatePassword(ctx, u.Id, hashStr); err != nil {
		return domain.User{}, err
	}
	u.Password = hashStr
	svc.emitUserSyncAsync(ctx, u, false)
	return u, nil
}

func (svc *UserServiceStruct) FindOrCreateByWechat(ctx context.Context,
	info domain.WeChatInfo) (domain.User, error) {
	// 先根据微信 OpenID 查询用户是否存在
	u, err := svc.repo.FindByWechat(ctx, info.OpenID)
	if err == nil {
		return u, nil
	}
	if !errors.Is(err, repository.ErrUserNotFound) {
		return domain.User{}, err
	}
	// 如果用户不存在，创建新用户
	u = domain.User{
		WeChatInfo: info,
	}
	err = svc.repo.Create(ctx, u)
	if err != nil {
		return u, err
	}
	// 这个u没有Id，因为是根据手机号查询的，所以没有Id
	// 这里需要从数据库中查询用户，才能获取到Id

	// TODO 这里会遇到主从延迟的问题
	created, err := svc.repo.FindByWechat(ctx, info.OpenID)
	if err != nil {
		return created, err
	}
	svc.emitUserSyncAsync(ctx, created, false)
	return created, nil

}
