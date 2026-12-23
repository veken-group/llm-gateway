package domain

import "time"

type M = map[string]any
type AdminUser struct {
	Id            int64     `gorm:"column:id" json:"id"`
	Username      string    `gorm:"column:username" json:"username"`
	Nickname      string    `gorm:"column:nickname" json:"nickname"`
	PasswordHash  string    `gorm:"column:password_hash" json:"-"`
	IsActive      bool      `gorm:"column:is_active" json:"isActive"`
	NeedChangePwd bool      `gorm:"column:need_change_pwd" json:"needChangePwd"`
	CreatedAt     time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (AdminUser) TableName() string { return "admin_users" }

type AdminRefreshSession struct {
	Id         int64      `gorm:"column:id" json:"id"`
	UserId     int64      `gorm:"column:user_id" json:"userId"`
	TokenHash  string     `gorm:"column:token_hash" json:"-"`
	DeviceType string     `gorm:"column:device_type" json:"deviceType"`
	ExpiresAt  time.Time  `gorm:"column:expires_at" json:"expiresAt"`
	RevokedAt  *time.Time `gorm:"column:revoked_at" json:"revokedAt"`
	CreatedAt  time.Time  `gorm:"column:created_at" json:"createdAt"`
}

func (AdminRefreshSession) TableName() string { return "admin_refresh_sessions" }

type GatewayNode struct {
	Id                int64      `gorm:"column:id" json:"id"`
	Name              string     `gorm:"column:name" json:"name"`
	BaseUrl           string     `gorm:"column:base_url" json:"baseUrl"`
	AdminUsername     string     `gorm:"column:admin_username" json:"adminUsername"`
	AdminPasswordEnc  string     `gorm:"column:admin_password_enc" json:"-"`
	IsPrimary         bool       `gorm:"column:is_primary" json:"isPrimary"`
	IsActive          bool       `gorm:"column:is_active" json:"isActive"`
	HealthStatus      string     `gorm:"column:health_status" json:"healthStatus"`
	Version           string     `gorm:"column:version" json:"version"`
	LastHealthCheckAt *time.Time `gorm:"column:last_health_check_at" json:"lastHealthCheckAt"`
	LastError         string     `gorm:"column:last_error" json:"lastError"`
	CreatedAt         time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt         time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (GatewayNode) TableName() string { return "gateway_nodes" }

type Provider struct {
	Id                  int64     `gorm:"column:id" json:"id"`
	Name                string    `gorm:"column:name" json:"name"`
	DisplayName         string    `gorm:"column:display_name" json:"displayName"`
	ProviderType        string    `gorm:"column:provider_type" json:"providerType"`
	BaseProviderType    string    `gorm:"column:base_provider_type" json:"baseProviderType"`
	BaseUrl             string    `gorm:"column:base_url" json:"baseUrl"`
	ApiKeyEnc           string    `gorm:"column:api_key_enc" json:"-"`
	ApiKeyMasked        string    `gorm:"column:api_key_masked" json:"apiKeyMasked"`
	AllowPrivateNetwork bool      `gorm:"column:allow_private_network" json:"allowPrivateNetwork"`
	IsActive            bool      `gorm:"column:is_active" json:"isActive"`
	CreatedAt           time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt           time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Provider) TableName() string { return "providers" }

type Model struct {
	Id               int64     `gorm:"column:id" json:"id"`
	ProviderId       int64     `gorm:"column:provider_id" json:"providerId"`
	ModelKey         string    `gorm:"column:model_key" json:"modelKey"`
	DisplayName      string    `gorm:"column:display_name" json:"displayName"`
	UpstreamModel    string    `gorm:"column:upstream_model" json:"upstreamModel"`
	ContextWindow    int64     `gorm:"column:context_window" json:"contextWindow"`
	InputPricePer1m  float64   `gorm:"column:input_price_per_1m" json:"inputPricePer1m"`
	CachedPricePer1m float64   `gorm:"column:cached_price_per_1m" json:"cachedPricePer1m"`
	OutputPricePer1m float64   `gorm:"column:output_price_per_1m" json:"outputPricePer1m"`
	IsActive         bool      `gorm:"column:is_active" json:"isActive"`
	CreatedAt        time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Model) TableName() string { return "models" }

type ModelPackage struct {
	Id          int64     `gorm:"column:id" json:"id"`
	Code        string    `gorm:"column:code" json:"code"`
	Name        string    `gorm:"column:name" json:"name"`
	Description string    `gorm:"column:description" json:"description"`
	IsActive    bool      `gorm:"column:is_active" json:"isActive"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (ModelPackage) TableName() string { return "model_packages" }

type ModelPackageItem struct {
	PackageId int64     `gorm:"column:package_id" json:"packageId"`
	ModelId   int64     `gorm:"column:model_id" json:"modelId"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (ModelPackageItem) TableName() string { return "model_package_items" }

type Team struct {
	Id                  int64     `gorm:"column:id" json:"id"`
	Code                string    `gorm:"column:code" json:"code"`
	Name                string    `gorm:"column:name" json:"name"`
	Description         string    `gorm:"column:description" json:"description"`
	BudgetUsd           *float64  `gorm:"column:budget_usd" json:"budgetUsd"`
	BudgetResetDuration string    `gorm:"column:budget_reset_duration" json:"budgetResetDuration"`
	TpmLimit            *int64    `gorm:"column:tpm_limit" json:"tpmLimit"`
	RpmLimit            *int64    `gorm:"column:rpm_limit" json:"rpmLimit"`
	IsActive            bool      `gorm:"column:is_active" json:"isActive"`
	CreatedAt           time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt           time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (Team) TableName() string { return "teams" }

type TeamPackage struct {
	TeamId    int64     `gorm:"column:team_id" json:"teamId"`
	PackageId int64     `gorm:"column:package_id" json:"packageId"`
	CreatedAt time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (TeamPackage) TableName() string { return "team_packages" }

type TeamNodeBinding struct {
	TeamId         int64      `gorm:"column:team_id" json:"teamId"`
	GatewayNodeId  int64      `gorm:"column:gateway_node_id" json:"gatewayNodeId"`
	ExternalTeamId string     `gorm:"column:external_team_id" json:"externalTeamId"`
	SyncStatus     string     `gorm:"column:sync_status" json:"syncStatus"`
	LastSyncedAt   *time.Time `gorm:"column:last_synced_at" json:"lastSyncedAt"`
	LastError      string     `gorm:"column:last_error" json:"lastError"`
}

func (TeamNodeBinding) TableName() string { return "team_node_bindings" }

type User struct {
	Id          int64     `gorm:"column:id" json:"id"`
	Username    string    `gorm:"column:username" json:"username"`
	DisplayName string    `gorm:"column:display_name" json:"displayName"`
	Email       string    `gorm:"column:email" json:"email"`
	TeamId      *int64    `gorm:"column:team_id" json:"teamId"`
	IsActive    bool      `gorm:"column:is_active" json:"isActive"`
	CreatedAt   time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (User) TableName() string { return "users" }

type VirtualKey struct {
	Id                  int64      `gorm:"column:id" json:"id"`
	UserId              int64      `gorm:"column:user_id" json:"userId"`
	TeamId              *int64     `gorm:"column:team_id" json:"teamId"`
	Alias               string     `gorm:"column:alias" json:"alias"`
	Description         string     `gorm:"column:description" json:"description"`
	KeyPrefix           string     `gorm:"column:key_prefix" json:"keyPrefix"`
	KeyHash             string     `gorm:"column:key_hash" json:"-"`
	KeyEnc              string     `gorm:"column:key_enc" json:"-"`
	BudgetUsd           *float64   `gorm:"column:budget_usd" json:"budgetUsd"`
	BudgetResetDuration string     `gorm:"column:budget_reset_duration" json:"budgetResetDuration"`
	TpmLimit            *int64     `gorm:"column:tpm_limit" json:"tpmLimit"`
	RpmLimit            *int64     `gorm:"column:rpm_limit" json:"rpmLimit"`
	IsActive            bool       `gorm:"column:is_active" json:"isActive"`
	RevokedAt           *time.Time `gorm:"column:revoked_at" json:"revokedAt"`
	SyncStatus          string     `gorm:"column:sync_status" json:"syncStatus"`
	LastSyncedAt        *time.Time `gorm:"column:last_synced_at" json:"lastSyncedAt"`
	LastSyncError       string     `gorm:"column:last_sync_error" json:"lastSyncError"`
	CreatedAt           time.Time  `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt           time.Time  `gorm:"column:updated_at" json:"updatedAt"`
}

func (VirtualKey) TableName() string { return "virtual_keys" }

type KeyExtraModel struct {
	VirtualKeyId int64     `gorm:"column:virtual_key_id" json:"virtualKeyId"`
	ModelId      int64     `gorm:"column:model_id" json:"modelId"`
	CreatedAt    time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (KeyExtraModel) TableName() string { return "key_extra_models" }

type VirtualKeyNodeBinding struct {
	VirtualKeyId     int64      `gorm:"column:virtual_key_id" json:"virtualKeyId"`
	GatewayNodeId    int64      `gorm:"column:gateway_node_id" json:"gatewayNodeId"`
	ExternalVkId     string     `gorm:"column:external_vk_id" json:"externalVkId"`
	SyncStatus       string     `gorm:"column:sync_status" json:"syncStatus"`
	SyncedModelsJson string     `gorm:"column:synced_models_json" json:"syncedModelsJson"`
	LastSyncedAt     *time.Time `gorm:"column:last_synced_at" json:"lastSyncedAt"`
	LastError        string     `gorm:"column:last_error" json:"lastError"`
}

func (VirtualKeyNodeBinding) TableName() string { return "virtual_key_node_bindings" }

type SyncTask struct {
	Id             int64     `gorm:"column:id" json:"id"`
	TaskType       string    `gorm:"column:task_type" json:"taskType"`
	EntityType     string    `gorm:"column:entity_type" json:"entityType"`
	EntityId       int64     `gorm:"column:entity_id" json:"entityId"`
	GatewayNodeId  int64     `gorm:"column:gateway_node_id" json:"gatewayNodeId"`
	IdempotencyKey string    `gorm:"column:idempotency_key" json:"idempotencyKey"`
	Status         string    `gorm:"column:status" json:"status"`
	Attempts       int64     `gorm:"column:attempts" json:"attempts"`
	MaxAttempts    int64     `gorm:"column:max_attempts" json:"maxAttempts"`
	NextRetryAt    time.Time `gorm:"column:next_retry_at" json:"nextRetryAt"`
	PayloadJson    string    `gorm:"column:payload_json" json:"-"`
	LastError      string    `gorm:"column:last_error" json:"lastError"`
	CreatedAt      time.Time `gorm:"column:created_at" json:"createdAt"`
	UpdatedAt      time.Time `gorm:"column:updated_at" json:"updatedAt"`
}

func (SyncTask) TableName() string { return "sync_tasks" }

type KeyRevealAudit struct {
	Id              int64     `gorm:"column:id" json:"id"`
	AdminUserId     int64     `gorm:"column:admin_user_id" json:"adminUserId"`
	AdminUsername   string    `gorm:"column:admin_username" json:"adminUsername"`
	VirtualKeyId    *int64    `gorm:"column:virtual_key_id" json:"virtualKeyId"`
	VirtualKeyAlias string    `gorm:"column:virtual_key_alias" json:"virtualKeyAlias"`
	Action          string    `gorm:"column:action" json:"action"`
	Outcome         string    `gorm:"column:outcome" json:"outcome"`
	ClientIp        string    `gorm:"column:client_ip" json:"clientIp"`
	UserAgent       string    `gorm:"column:user_agent" json:"userAgent"`
	Reason          string    `gorm:"column:reason" json:"reason"`
	CreatedAt       time.Time `gorm:"column:created_at" json:"createdAt"`
}

func (KeyRevealAudit) TableName() string { return "key_reveal_audits" }
