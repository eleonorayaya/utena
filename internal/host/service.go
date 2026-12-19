package host

import (
	"context"
	"slices"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/model"
)

type Hosts interface {
	Create(ctx context.Context, h *model.Host) error
	Get(ctx context.Context, name string) (model.Host, error)
	ByIDs(ctx context.Context, ids []string) ([]model.Host, error)
	List(ctx context.Context) ([]model.Host, error)
	Delete(ctx context.Context, name string) error
}

type Service struct {
	store Hosts
}

func NewService(store Hosts) *Service { return &Service{store: store} }

func toAPI(h model.Host) api.Host { return api.Host{Name: h.Name, Endpoint: h.Endpoint} }

func (s *Service) Create(ctx context.Context, name, endpoint string) (api.Host, error) {
	if err := api.ValidateHostName(name); err != nil {
		return api.Host{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	if err := api.ValidateEndpoint(endpoint); err != nil {
		return api.Host{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	h := model.Host{Name: name, Endpoint: endpoint}
	if err := s.store.Create(ctx, &h); err != nil {
		return api.Host{}, err
	}
	return toAPI(h), nil
}

func (s *Service) Get(ctx context.Context, name string) (api.Host, error) {
	if err := api.ValidateHostName(name); err != nil {
		return api.Host{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	h, err := s.store.Get(ctx, name)
	if err != nil {
		return api.Host{}, err
	}
	return toAPI(h), nil
}

func (s *Service) Lookup(ctx context.Context, name string) (model.Host, error) {
	if err := api.ValidateHostName(name); err != nil {
		return model.Host{}, apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	return s.store.Get(ctx, name)
}

func (s *Service) ByIDs(ctx context.Context, ids []string) (map[string]model.Host, error) {
	rows, err := s.store.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]model.Host, len(rows))
	for _, h := range rows {
		out[h.ID] = h
	}
	return out, nil
}

func (s *Service) List(ctx context.Context) ([]api.Host, error) {
	rows, err := s.store.List(ctx)
	if err != nil {
		return nil, err
	}
	hosts := make([]api.Host, 0, len(rows))
	for _, h := range rows {
		hosts = append(hosts, toAPI(h))
	}
	slices.SortFunc(hosts, func(a, b api.Host) int { return strings.Compare(a.Name, b.Name) })
	return hosts, nil
}

func (s *Service) Delete(ctx context.Context, name string) error {
	if err := api.ValidateHostName(name); err != nil {
		return apperror.Wrap(apperror.Invalid, err.Error(), err)
	}
	return s.store.Delete(ctx, name)
}
