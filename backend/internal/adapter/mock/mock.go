package mock

import (
	"context"
	"crypto/rand"
	"fmt"
	. "github.com/llm-gateway/backend/internal/adapter"
	. "github.com/llm-gateway/backend/internal/domain"
	"sync"
)

type Gateway struct {
	sync.Mutex
	Policies map[string]Policy
	Values   map[string]string
	Aliases  map[string]map[string]string
	Err      error
}

func (g *Gateway) HealthCheck(context.Context) (string, error)                  { return "mock", g.Err }
func (g *Gateway) SyncProviderPricing(context.Context, Provider, []Model) error { return g.Err }
func (g *Gateway) SyncProvider(_ context.Context, p Provider, _ string, aliases map[string]string) error {
	g.Lock()
	defer g.Unlock()
	if g.Err != nil {
		return g.Err
	}
	if g.Aliases == nil {
		g.Aliases = map[string]map[string]string{}
	}
	cp := map[string]string{}
	for k, v := range aliases {
		cp[k] = v
	}
	g.Aliases[p.Name] = cp
	return nil
}
func (g *Gateway) SyncTeam(_ context.Context, t Team, _ string) (string, error) {
	return fmt.Sprint(t.Id), g.Err
}
func (g *Gateway) CreateVirtualKey(ctx context.Context, p Policy) (Remote, error) {
	id := fmt.Sprint(p.Key.Id)
	val := "sk-bf-" + rand.Text()
	if err := g.UpdateVirtualKey(ctx, id, p); err != nil {
		return Remote{}, err
	}
	g.Lock()
	if g.Values == nil {
		g.Values = map[string]string{}
	}
	g.Values[id] = val
	g.Unlock()
	return Remote{ID: id, Value: val}, nil
}
func (g *Gateway) UpdateVirtualKey(_ context.Context, id string, p Policy) error {
	g.Lock()
	defer g.Unlock()
	if g.Err != nil {
		return g.Err
	}
	if g.Policies == nil {
		g.Policies = map[string]Policy{}
	}
	g.Policies[id] = p
	return nil
}
func (g *Gateway) RotateVirtualKey(_ context.Context, id string) (Remote, error) {
	if g.Err != nil {
		return Remote{}, g.Err
	}
	val := "sk-bf-" + rand.Text()
	g.Lock()
	if g.Values == nil {
		g.Values = map[string]string{}
	}
	g.Values[id] = val
	g.Unlock()
	return Remote{ID: id, Value: val}, nil
}
func (g *Gateway) DeleteVirtualKey(_ context.Context, id string) error {
	g.Lock()
	defer g.Unlock()
	if g.Err == nil {
		delete(g.Policies, id)
	}
	return g.Err
}
func (g *Gateway) ListTeams(context.Context) ([]Remote, error) { return nil, g.Err }
func (g *Gateway) ListVirtualKeys(context.Context) ([]Remote, error) {
	g.Lock()
	defer g.Unlock()
	v := []Remote{}
	for id, p := range g.Policies {
		v = append(v, Remote{ID: id, Name: p.Key.Alias, Value: g.Values[id]})
	}
	return v, g.Err
}
