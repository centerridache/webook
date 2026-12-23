package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/webook-project/webook/webook/internal/domain"
	"github.com/webook-project/webook/webook/internal/repository/cache"
	"github.com/webook-project/webook/webook/internal/repository/dao"
)

var (
	ErrUserDuplicateEmail = dao.ErrUserDuplicateEmail
	ErrUserNotFound       = dao.ErrUserNotFound
)

type UserRepository interface {
	UpdateById(ctx context.Context, u domain.User) error
	UpdatePassword(ctx context.Context, id int64, passwordHash string) error
	FindByEmail(ctx context.Context, email string) (domain.User, error)
	Create(ctx context.Context, u domain.User) error
	FindById(ctx context.Context, id int64) (domain.User, error)
	FindByPhone(ctx context.Context, phone string) (domain.User, error)
	FindByWechat(ctx context.Context, openID string) (domain.User, error)
}

type CacheUserRepository struct {
	dao   dao.UserDao
	cache cache.UserCache
}

func (r *CacheUserRepository) FindByWechat(ctx context.Context, openID string) (domain.User, error) {
	u, err := r.dao.FindByWechat(ctx, openID)
	if err != nil {
		return domain.User{}, err
	}
	return r.entityToDomain(u), nil
}

func NewCachedUserRepository(dao dao.UserDao, c cache.UserCache) UserRepository {
	return &CacheUserRepository{
		dao:   dao,
		cache: c,
	}
}

func (r *CacheUserRepository) UpdateById(ctx context.Context, u domain.User) error {
	err := r.dao.UpdateById(ctx, dao.User{
		Id:       u.Id,
		Nickname: u.Nickname,
		Birthday: u.Birthday.UnixMilli(),
		AboutMe:  u.AboutMe,
	})
	if err != nil {
		return err
	}
	// 写后淘汰缓存，避免 Profile 仍读到旧资料
	_ = r.cache.Delete(ctx, u.Id)
	ue, err := r.dao.FindById(ctx, u.Id)
	if err != nil {
		return nil
	}
	fresh := r.entityToDomain(ue)
	if setErr := r.cache.Set(ctx, fresh); setErr != nil {
		// 已删旧缓存，Set 失败时下次读会回源 DB
		return nil
	}
	return nil
}

func (r *CacheUserRepository) UpdatePassword(ctx context.Context, id int64, passwordHash string) error {
	return r.dao.UpdatePassword(ctx, id, passwordHash)
}

func (r *CacheUserRepository) FindByEmail(ctx context.Context, email string) (domain.User, error) {
	u, err := r.dao.FindByEmail(ctx, email)
	if err != nil {
		return domain.User{}, err
	}
	return r.entityToDomain(u), nil
}

func (r *CacheUserRepository) Create(ctx context.Context, u domain.User) error {
	return r.dao.Insert(ctx, r.domainToEntity(u))
	// 这里操作缓存
}

func (r *CacheUserRepository) FindById(ctx context.Context, id int64) (domain.User, error) {
	// 从数据库中查询用户
	//u, err := r.dao.FindById(ctx, id)
	//if err != nil {
	//	return domain.User{}, err
	//}
	//return domain.User{
	//	Id:       u.Id,
	//	Email:    u.Email,
	//	Nickname: u.Nickname,
	//	Birthday: time.UnixMilli(u.Birthday),
	//	AboutMe:  u.AboutMe,
	//}, nil

	u, err := r.cache.Get(ctx, id)
	// 缓存里面有数据，缓存没有数据，缓存出错三种错误
	if err == nil {
		return u, nil
	}
	// 没这个数据
	//去数据库查
	// 尝试去数据库查询
	if ctx.Value("limited") == "true" {
		// 不去了
		return domain.User{}, errors.New("触发限流，缓存未命中，不查询数据库")
	}
	ue, err := r.dao.FindById(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	u = r.entityToDomain(ue)

	//_ = r.cache.Set(ctx, u)
	//if err != nil {
	//	// 打日志，做监控就好
	//}
	baseCtx := context.WithoutCancel(ctx)
	go func() {
		cCtx, cancel := context.WithTimeout(baseCtx, 2*time.Second)
		defer cancel()
		_ = r.cache.Set(cCtx, u)
	}()
	return u, nil
	// 这里怎么办 err = io.EOF
	// 加载的话，需要做好兜底，万一 Redis 挂了，需要保护住数据库
	// 也就是数据库限流

	// 不加载的话，用户体验差
}

func (r *CacheUserRepository) FindByPhone(ctx context.Context, phone string) (domain.User, error) {
	u, err := r.dao.FindByPhone(ctx, phone)
	if err != nil {
		return domain.User{}, err
	}
	return r.entityToDomain(u), nil
}

func (r *CacheUserRepository) domainToEntity(u domain.User) dao.User {
	return dao.User{
		Id: u.Id,
		Email: sql.NullString{
			String: u.Email,
			Valid:  u.Email != "",
		},
		Password: u.Password,
		WechatUnionID: sql.NullString{
			String: u.WeChatInfo.UnionID,
			Valid:  u.WeChatInfo.UnionID != "",
		},
		WechatOpenID: sql.NullString{
			String: u.WeChatInfo.OpenID,
			Valid:  u.WeChatInfo.OpenID != "",
		},
		Phone: sql.NullString{
			String: u.Phone,
			Valid:  u.Phone != "",
		},
		Nickname: u.Nickname,
		Birthday: u.Birthday.UnixMilli(),
		AboutMe:  u.AboutMe,
		Ctime:    u.Ctime.UnixMilli(),
	}
}

func (r *CacheUserRepository) entityToDomain(u dao.User) domain.User {
	return domain.User{
		Id:       u.Id,
		Email:    u.Email.String,
		Password: u.Password,
		Phone:    u.Phone.String,
		WeChatInfo: domain.WeChatInfo{
			UnionID: u.WechatUnionID.String,
			OpenID:  u.WechatOpenID.String,
		},
		Nickname: u.Nickname,
		Birthday: time.UnixMilli(u.Birthday),
		AboutMe:  u.AboutMe,
		Ctime:    time.UnixMilli(u.Ctime),
	}
}
