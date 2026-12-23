package adapter

import (
	"context"
	"errors"
	. "github.com/llm-gateway/backend/internal/domain"
)

var ErrMissing = errors.New("remote virtual key does not exist")

type Remote struct {
	ID, Name, Value string
	Metadata        M
	ProviderConfigs []M `json:"provider_configs"`
}
type Policy struct {
	Key    VirtualKey
	TeamID string
	Models []string
}
type GatewayAdapter interface {
	HealthCheck(context.Context) (string, error)
	SyncProviderPricing(context.Context, Provider, []Model) error
	SyncProvider(context.Context, Provider, string, map[string]string) error
	SyncTeam(context.Context, Team, string) (string, error)
	CreateVirtualKey(context.Context, Policy) (Remote, error)
	UpdateVirtualKey(context.Context, string, Policy) error
	RotateVirtualKey(context.Context, string) (Remote, error)
	DeleteVirtualKey(context.Context, string) error
	ListTeams(context.Context) ([]Remote, error)
	ListVirtualKeys(context.Context) ([]Remote, error)
}
type Factory func(GatewayNode, string) GatewayAdapter
