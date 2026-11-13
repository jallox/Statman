package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"statman/apps/server/internal/domain"
)

func statusPageConfigRaw(config domain.StatusPageConfig) (json.RawMessage, error) {
	if config == (domain.StatusPageConfig{}) {
		return json.RawMessage("{}"), nil
	}
	return encodeJSON(config)
}

type statusPageRepository struct {
	base
}

func (r *statusPageRepository) Create(ctx context.Context, page *domain.StatusPage) error {
	config, err := statusPageConfigRaw(page.Config)
	if err != nil {
		return fmt.Errorf("create status page: %w", err)
	}
	row, err := r.queries.CreateStatusPage(ctx, CreateStatusPageParams{
		Name:     page.Name,
		Slug:     page.Slug,
		IsPublic: page.IsPublic,
		Config:   config,
	})
	if err != nil {
		return fmt.Errorf("create status page: %w", mapError(err))
	}
	*page = statusPageFromRow(row)
	return nil
}

func (r *statusPageRepository) Update(ctx context.Context, page *domain.StatusPage) error {
	config, err := statusPageConfigRaw(page.Config)
	if err != nil {
		return fmt.Errorf("update status page %s: %w", page.ID, err)
	}
	row, err := r.queries.UpdateStatusPage(ctx, UpdateStatusPageParams{
		Name:     page.Name,
		Slug:     page.Slug,
		IsPublic: page.IsPublic,
		Config:   config,
		ID:       page.ID,
	})
	if err != nil {
		return fmt.Errorf("update status page %s: %w", page.ID, mapError(err))
	}
	*page = statusPageFromRow(row)
	return nil
}

func (r *statusPageRepository) Delete(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.DeleteStatusPage(ctx, id)
	if err != nil {
		return fmt.Errorf("delete status page %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete status page "+id.String())
}

func (r *statusPageRepository) Get(ctx context.Context, id uuid.UUID) (*domain.StatusPage, error) {
	row, err := r.queries.GetStatusPage(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("get status page %s: %w", id, mapError(err))
	}
	page := statusPageFromRow(row)
	return &page, nil
}

func (r *statusPageRepository) GetBySlug(ctx context.Context, slug string) (*domain.StatusPage, error) {
	row, err := r.queries.GetStatusPageBySlug(ctx, slug)
	if err != nil {
		return nil, fmt.Errorf("get status page by slug %q: %w", slug, mapError(err))
	}
	page := statusPageFromRow(row)
	return &page, nil
}

func (r *statusPageRepository) List(ctx context.Context) ([]domain.StatusPage, error) {
	rows, err := r.queries.ListStatusPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list status pages: %w", mapError(err))
	}

	pages := make([]domain.StatusPage, 0, len(rows))
	for _, row := range rows {
		pages = append(pages, statusPageFromRow(row))
	}
	return pages, nil
}

func (r *statusPageRepository) ListComponents(ctx context.Context, pageID uuid.UUID) ([]domain.StatusPageComponent, error) {
	rows, err := r.queries.ListStatusPageComponents(ctx, pageID)
	if err != nil {
		return nil, fmt.Errorf("list status page components for %s: %w", pageID, mapError(err))
	}

	components := make([]domain.StatusPageComponent, 0, len(rows))
	for _, row := range rows {
		components = append(components, statusPageComponentFromRow(row))
	}
	return components, nil
}

func (r *statusPageRepository) CreateComponent(ctx context.Context, component *domain.StatusPageComponent) error {
	row, err := r.queries.CreateStatusPageComponent(ctx, CreateStatusPageComponentParams{
		StatusPageID:   component.StatusPageID,
		Name:           component.Name,
		Description:    component.Description,
		MonitorID:      component.MonitorID,
		MonitorGroupID: component.MonitorGroupID,
		SortOrder:      toInt32(component.SortOrder),
		ShowUptime:     component.ShowUptime,
	})
	if err != nil {
		return fmt.Errorf("create status page component: %w", mapError(err))
	}
	*component = statusPageComponentFromRow(row)
	return nil
}

func (r *statusPageRepository) UpdateComponent(ctx context.Context, component *domain.StatusPageComponent) error {
	row, err := r.queries.UpdateStatusPageComponent(ctx, UpdateStatusPageComponentParams{
		Name:           component.Name,
		Description:    component.Description,
		MonitorID:      component.MonitorID,
		MonitorGroupID: component.MonitorGroupID,
		SortOrder:      toInt32(component.SortOrder),
		ShowUptime:     component.ShowUptime,
		ID:             component.ID,
		StatusPageID:   component.StatusPageID,
	})
	if err != nil {
		return fmt.Errorf("update status page component %s: %w", component.ID, mapError(err))
	}
	*component = statusPageComponentFromRow(row)
	return nil
}

func (r *statusPageRepository) DeleteComponent(ctx context.Context, id, pageID uuid.UUID) error {
	affected, err := r.queries.DeleteStatusPageComponent(ctx, DeleteStatusPageComponentParams{
		ID:           id,
		StatusPageID: pageID,
	})
	if err != nil {
		return fmt.Errorf("delete status page component %s: %w", id, mapError(err))
	}
	return notFoundIfZero(affected, "delete status page component "+id.String())
}

type workspaceRepository struct {
	base
}

func (r *workspaceRepository) Get(ctx context.Context) (*domain.WorkspaceSettings, error) {
	row, err := r.queries.GetWorkspaceSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("get workspace settings: %w", mapError(err))
	}
	settings := workspaceFromRow(row)
	return &settings, nil
}

func (r *workspaceRepository) Update(ctx context.Context, settings *domain.WorkspaceSettings) error {
	branding, err := encodeMap(settings.Branding)
	if err != nil {
		return fmt.Errorf("update workspace settings: %w", err)
	}
	row, err := r.queries.UpdateWorkspaceSettings(ctx, UpdateWorkspaceSettingsParams{
		Name:      settings.Name,
		Timezone:  settings.Timezone,
		PublicUrl: settings.PublicURL,
		Branding:  branding,
	})
	if err != nil {
		return fmt.Errorf("update workspace settings: %w", mapError(err))
	}
	*settings = workspaceFromUpdateRow(row)
	return nil
}
