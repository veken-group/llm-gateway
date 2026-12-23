package service

import (
	"context"
	"errors"
	"github.com/llm-gateway/backend/internal/config"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/ronannnn/infra/msg"
	"github.com/ronannnn/infra/security/authn"
	"github.com/ronannnn/infra/security/authn/jwt"
	"gorm.io/gorm"
	"time"
)

type Auth struct {
	DB              *gorm.DB
	Access, Refresh *jwt.Codec
}

func NewAuth(d *gorm.DB, c config.Config) (*Auth, error) {
	if e := jwt.ValidateConfigs(&c.Access, &c.Refresh); e != nil {
		return nil, e
	}
	a, e := jwt.NewAccessCodec(&c.Access)
	if e != nil {
		return nil, e
	}
	b, e := jwt.NewRefreshCodec(&c.Refresh)
	return &Auth{d, a, b}, e
}
func Bootstrap(d *gorm.DB, c config.Config) (id int64, err error) {
	defer Guard(&err)
	err = d.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector.Name() == "postgres" {
			check(tx.Exec("SELECT pg_advisory_xact_lock(92712345)").Error)
		}
		if c.Admin != "" && c.Password != "" && count(tx.Table("admin_users")) == 0 {
			h, e := authn.HashPassword(c.Password)
			check(e)
			check(tx.Create(&AdminUser{Username: c.Admin, Nickname: "Administrator", PasswordHash: h, IsActive: true}).Error)
		}
		if c.Node != "" && c.URL != "" && count(tx.Table("gateway_nodes")) == 0 {
			n := GatewayNode{Name: c.Node, BaseUrl: c.URL, AdminUsername: c.Username, AdminPasswordEnc: c.Box.Encrypt(c.Secret), IsPrimary: true, IsActive: true, HealthStatus: "unknown"}
			check(tx.Create(&n).Error)
			id = n.Id
		}
		return nil
	})
	return
}
func (a *Auth) Handle(ctx context.Context, op string, in M) (out any, err error) {
	defer Guard(&err)
	d := a.DB.WithContext(ctx)
	uid := int64(authn.UserID(ctx))
	unauth := msg.NewFailure(msg.Unauthenticated, "auth.access_token_invalid", "认证失败或登录已过期")
	if op == "refresh" {
		unauth = msg.NewFailure(msg.Unauthenticated, "auth.refresh_token_invalid", "刷新令牌无效或已过期")
	}
	if op == "logout" {
		return nil, d.Table("admin_refresh_sessions").Where("user_id=? AND revoked_at IS NULL", uid).Update("revoked_at", time.Now()).Error
	}
	if op == "me" {
		u := one[AdminUser](d, uid)
		if !u.IsActive {
			return nil, unauth
		}
		return M{"id": u.Id, "username": u.Username, "nickname": u.Nickname, "needChangePwd": u.NeedChangePwd, "roleIds": []int{1}}, nil
	}
	var u AdminUser
	if op == "login" {
		name, _ := in["username"].(string)
		pw, _ := in["password"].(string)
		if e := d.Where("username=? AND is_active", name).Take(&u).Error; e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, e
		}
		if u.Id == 0 || !authn.CheckPassword(u.PasswordHash, pw) {
			return nil, unauth
		}
	}
	err = d.Transaction(func(tx *gorm.DB) error {
		if op == "refresh" {
			token, _ := in["refreshToken"].(string)
			if _, e := a.Refresh.Parse(token); e != nil {
				return unauth
			}
			hash := crypto.Hash(token)
			var sess AdminRefreshSession
			if e := tx.Where("token_hash=? AND revoked_at IS NULL AND expires_at>?", hash, time.Now()).Take(&sess).Error; e != nil {
				if !errors.Is(e, gorm.ErrRecordNotFound) {
					return e
				}
				return unauth
			}
			revoked := tx.Model(&sess).Where("revoked_at IS NULL").Update("revoked_at", time.Now())
			check(revoked.Error)
			if revoked.RowsAffected != 1 {
				return unauth
			}
			if e := tx.Where("id=? AND is_active", sess.UserId).Take(&u).Error; e != nil {
				if !errors.Is(e, gorm.ErrRecordNotFound) {
					return e
				}
				return unauth
			}
		}
		claims := M{"userId": uint(u.Id), "username": u.Username}
		access, e := a.Access.Sign(claims, 30*time.Minute)
		check(e)
		refresh, e := a.Refresh.Sign(claims, 7*24*time.Hour)
		check(e)
		check(tx.Create(&AdminRefreshSession{UserId: u.Id, TokenHash: crypto.Hash(refresh), DeviceType: "web", ExpiresAt: time.Now().Add(7 * 24 * time.Hour)}).Error)
		v := M{"accessToken": access, "refreshToken": refresh}
		if op == "login" {
			v["user"] = M{"id": u.Id, "username": u.Username}
		}
		out = v
		return nil
	})
	return
}
