package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/llm-gateway/backend/internal/crypto"
	. "github.com/llm-gateway/backend/internal/domain"
	"github.com/ronannnn/infra/msg"
	"github.com/ronannnn/infra/security/authn"
	"gorm.io/gorm"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	StepUpPurposeKeyReveal  = "key_reveal"
	StepUpDefaultTTL        = 2 * time.Minute
	StepUpMaxFailedAttempts = 5
	StepUpLockoutWindow     = 10 * time.Minute
	RevealMaxPerWindow      = 20
	RevealRateWindow        = 5 * time.Minute
)

type stepUpClaims struct {
	UID     int64  `json:"uid"`
	Purpose string `json:"purpose"`
	JTI     string `json:"jti"`
	IatNs   int64  `json:"iatNs"`
	ExpUnix int64  `json:"exp"`
}

type StepUpManager struct {
	DB            *gorm.DB
	secret        []byte
	TTL           time.Duration
	mu            sync.Mutex
	failedAuth    map[int64][]time.Time
	revealHits    map[int64][]time.Time
	revokedBefore map[int64]time.Time
}

func NewStepUp(db *gorm.DB, accessSecret string) *StepUpManager {
	sum := sha256.Sum256([]byte(accessSecret + ":llm-gateway:step-up:v1"))
	return &StepUpManager{
		DB:            db,
		secret:        sum[:],
		TTL:           StepUpDefaultTTL,
		failedAuth:    map[int64][]time.Time{},
		revealHits:    map[int64][]time.Time{},
		revokedBefore: map[int64]time.Time{},
	}
}

func (m *StepUpManager) ttl() time.Duration {
	if m.TTL > 0 {
		return m.TTL
	}
	return StepUpDefaultTTL
}

func pruneWindow(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}

func trimStr(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func (m *StepUpManager) recordAudit(ctx context.Context, admin AdminUser, keyID *int64, keyAlias, action, outcome, clientIP, userAgent, reason string) {
	if m.DB == nil || admin.Id == 0 {
		return
	}
	_ = m.DB.WithContext(ctx).Create(&KeyRevealAudit{
		AdminUserId:     admin.Id,
		AdminUsername:   admin.Username,
		VirtualKeyId:    keyID,
		VirtualKeyAlias: trimStr(keyAlias, 150),
		Action:          action,
		Outcome:         outcome,
		ClientIp:        trimStr(clientIP, 128),
		UserAgent:       trimStr(userAgent, 512),
		Reason:          trimStr(reason, 300),
		CreatedAt:       time.Now(),
	}).Error
}

func (m *StepUpManager) sign(claims stepUpClaims) (string, error) {
	raw, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte("v1." + payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return "v1." + payload + "." + sig, nil
}

func (m *StepUpManager) ValidateToken(token string, adminID int64, purpose string) error {
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "需要完成管理员二次身份验证后方可查看/复制明文密钥")
	}
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expectedSig := mac.Sum(nil)
	gotSig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || subtle.ConstantTimeCompare(gotSig, expectedSig) != 1 {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "二次鉴权令牌无效，请重新验证管理员密码")
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "二次鉴权令牌无效，请重新验证管理员密码")
	}
	var claims stepUpClaims
	if err := json.Unmarshal(rawPayload, &claims); err != nil {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "二次鉴权令牌无效，请重新验证管理员密码")
	}
	now := time.Now()
	if claims.UID != adminID || claims.Purpose != purpose || now.Unix() > claims.ExpUnix {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "二次鉴权已过期或身份不匹配，请重新输入管理员密码验证")
	}
	m.mu.Lock()
	revBefore := m.revokedBefore[adminID]
	m.mu.Unlock()
	if !revBefore.IsZero() && claims.IatNs <= revBefore.UnixNano() {
		return msg.NewFailure(msg.PermissionDenied, "auth.step_up_required", "二次鉴权会话已锁定，请重新输入管理员密码验证")
	}
	return nil
}

func (m *StepUpManager) Revoke(adminID int64) {
	if adminID <= 0 {
		return
	}
	m.mu.Lock()
	m.revokedBefore[adminID] = time.Now()
	m.mu.Unlock()
}

func (m *StepUpManager) VerifyAndIssue(ctx context.Context, adminID int64, password, purpose, clientIP, userAgent string) (M, error) {
	if purpose == "" {
		purpose = StepUpPurposeKeyReveal
	}
	if purpose != StepUpPurposeKeyReveal {
		return nil, msg.NewFailure(msg.ValidationFailed, "auth.step_up_invalid_purpose", "不支持的二次鉴权用途")
	}
	if strings.TrimSpace(password) == "" {
		return nil, msg.NewFailure(msg.ValidationFailed, "auth.step_up_password_required", "请输入管理员密码完成二次验证")
	}
	d := m.DB.WithContext(ctx)
	var u AdminUser
	if err := d.Where("id=? AND is_active", adminID).Take(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, msg.NewFailure(msg.PermissionDenied, "auth.step_up_forbidden", "当前管理员账号不可用")
		}
		return nil, err
	}

	now := time.Now()
	m.mu.Lock()
	failures := pruneWindow(m.failedAuth[adminID], now.Add(-StepUpLockoutWindow))
	m.failedAuth[adminID] = failures
	locked := len(failures) >= StepUpMaxFailedAttempts
	var retryAfter int
	if locked {
		retryAfter = max(1, int(time.Until(failures[0].Add(StepUpLockoutWindow)).Seconds()))
	}
	m.mu.Unlock()
	if locked {
		m.recordAudit(ctx, u, nil, "", "step_up_auth", "denied_rate_limit", clientIP, userAgent, fmt.Sprintf("locked for %ds", retryAfter))
		return nil, msg.NewFailure(msg.RateLimited, "auth.step_up_rate_limited", fmt.Sprintf("二次验证连续失败次数过多，请 %d 秒后重试", retryAfter))
	}

	if !authn.CheckPassword(u.PasswordHash, password) {
		m.mu.Lock()
		m.failedAuth[adminID] = append(pruneWindow(m.failedAuth[adminID], now.Add(-StepUpLockoutWindow)), now)
		remaining := max(0, StepUpMaxFailedAttempts-len(m.failedAuth[adminID]))
		m.mu.Unlock()
		m.recordAudit(ctx, u, nil, "", "step_up_auth", "denied_password", clientIP, userAgent, "")
		if remaining == 0 {
			return nil, msg.NewFailure(msg.RateLimited, "auth.step_up_rate_limited", "管理员密码错误次数已达上限，已临时锁定 10 分钟")
		}
		return nil, msg.NewFailure(msg.PermissionDenied, "auth.step_up_invalid_password", fmt.Sprintf("管理员密码错误，还可以尝试 %d 次", remaining))
	}

	m.mu.Lock()
	delete(m.failedAuth, adminID)
	m.mu.Unlock()

	expiresAt := now.Add(m.ttl())
	token, err := m.sign(stepUpClaims{
		UID:     u.Id,
		Purpose: purpose,
		JTI:     rand.Text(),
		IatNs:   now.UnixNano(),
		ExpUnix: expiresAt.Unix(),
	})
	if err != nil {
		return nil, err
	}
	m.recordAudit(ctx, u, nil, "", "step_up_auth", "succeeded", clientIP, userAgent, "")
	return M{
		"stepUpToken": token,
		"purpose":     purpose,
		"expiresAt":   expiresAt.UTC().Format(time.RFC3339),
		"ttlSeconds":  int(m.ttl().Seconds()),
	}, nil
}

func (m *StepUpManager) recoverLegacyPlaintext(ctx context.Context, svc *Service, k VirtualKey) (string, error) {
	d := svc.DB.WithContext(ctx)
	var bindings []VirtualKeyNodeBinding
	if err := d.Where("virtual_key_id=? AND external_vk_id<>''", k.Id).Find(&bindings).Error; err != nil || len(bindings) == 0 {
		return "", errors.New("no node binding available")
	}
	bindingByNode := map[int64]string{}
	for _, b := range bindings {
		bindingByNode[b.GatewayNodeId] = b.ExternalVkId
	}
	var nodes []GatewayNode
	if err := d.Where("is_active").Order("is_primary desc, id").Find(&nodes).Error; err != nil {
		return "", err
	}
	for _, n := range nodes {
		extID := bindingByNode[n.Id]
		if extID == "" {
			continue
		}
		pass, err := svc.Box.Decrypt(n.AdminPasswordEnc)
		if err != nil {
			continue
		}
		remoteKeys, err := svc.Factory(n, pass).ListVirtualKeys(ctx)
		if err != nil {
			continue
		}
		for _, rk := range remoteKeys {
			if rk.ID == extID && rk.Value != "" {
				if k.KeyHash != "" && crypto.Hash(rk.Value) != k.KeyHash {
					continue
				}
				return rk.Value, nil
			}
		}
	}
	return "", errors.New("plaintext not recoverable from active nodes")
}

func (m *StepUpManager) RevealVirtualKey(ctx context.Context, svc *Service, adminID, keyID int64, stepUpToken, reason, clientIP, userAgent string) (M, error) {
	d := m.DB.WithContext(ctx)
	var u AdminUser
	if err := d.Where("id=? AND is_active", adminID).Take(&u).Error; err != nil {
		return nil, msg.NewFailure(msg.PermissionDenied, "auth.step_up_forbidden", "当前管理员账号不可用")
	}
	var k VirtualKey
	if err := d.Where("id=?", keyID).Take(&k).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	kid := k.Id

	if err := m.ValidateToken(stepUpToken, adminID, StepUpPurposeKeyReveal); err != nil {
		m.recordAudit(ctx, u, &kid, k.Alias, "reveal_copy", "denied_step_up", clientIP, userAgent, reason)
		return nil, err
	}

	now := time.Now()
	m.mu.Lock()
	hits := pruneWindow(m.revealHits[adminID], now.Add(-RevealRateWindow))
	if len(hits) >= RevealMaxPerWindow {
		m.revealHits[adminID] = hits
		m.mu.Unlock()
		m.recordAudit(ctx, u, &kid, k.Alias, "reveal_copy", "denied_rate_limit", clientIP, userAgent, reason)
		return nil, msg.NewFailure(msg.RateLimited, "key.reveal_rate_limited", "短时间内查看明文密钥次数过多，请稍后再试")
	}
	m.revealHits[adminID] = append(hits, now)
	m.mu.Unlock()

	if k.RevokedAt != nil {
		m.recordAudit(ctx, u, &kid, k.Alias, "reveal_copy", "denied_revoked", clientIP, userAgent, reason)
		return nil, msg.NewFailure(msg.Conflict, "key.revoked", "该 Virtual Key 已被吊销，无法查看或复制明文")
	}

	var plain string
	if k.KeyEnc != "" {
		dec, err := svc.Box.Decrypt(k.KeyEnc)
		if err == nil && dec != "" {
			plain = dec
		}
	}
	if plain == "" {
		recovered, err := m.recoverLegacyPlaintext(ctx, svc, k)
		if err == nil && recovered != "" {
			plain = recovered
			_ = d.Table("virtual_keys").Where("id=?", k.Id).Update("key_enc", svc.Box.Encrypt(plain)).Error
		}
	}
	if plain == "" || (k.KeyHash != "" && crypto.Hash(plain) != k.KeyHash) {
		m.recordAudit(ctx, u, &kid, k.Alias, "reveal_copy", "denied_unavailable", clientIP, userAgent, reason)
		return nil, msg.NewFailure(msg.Conflict, "key.secret_unavailable", "该历史密钥未保存加密密文且无法从节点校验恢复，请使用「轮换 Key」重新签发")
	}

	m.recordAudit(ctx, u, &kid, k.Alias, "reveal_copy", "succeeded", clientIP, userAgent, reason)
	return M{
		"keyId":        k.Id,
		"alias":        k.Alias,
		"keyPrefix":    k.KeyPrefix,
		"plaintextKey": plain,
	}, nil
}

func (m *StepUpManager) ListRevealAudits(ctx context.Context, q url.Values) (out M, err error) {
	defer Guard(&err)
	d := m.DB.WithContext(ctx)
	db := d.Table("key_reveal_audits")
	if rawKeyID := strings.TrimSpace(q.Get("keyId")); rawKeyID != "" {
		kid, e := strconv.ParseInt(rawKeyID, 10, 64)
		require(e == nil && kid > 0)
		db = db.Where("virtual_key_id=?", kid)
	}
	if outcome := strings.TrimSpace(q.Get("outcome")); outcome != "" {
		db = db.Where("outcome=?", outcome)
	}
	if action := strings.TrimSpace(q.Get("action")); action != "" {
		db = db.Where("action=?", action)
	}
	total := count(db.Session(&gorm.Session{}))
	p, n := Page(q)
	rows := all[KeyRevealAudit](db.Order("id desc").Offset((p - 1) * n).Limit(n))
	return M{
		"items":    rows,
		"total":    total,
		"page":     p,
		"pageSize": n,
	}, nil
}
