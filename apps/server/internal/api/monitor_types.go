package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"statman/apps/server/internal/api/oapi"
)

func (s *server) listMonitorTypes(w http.ResponseWriter, r *http.Request) {
	descriptors := s.deps.Checkers.Descriptors()
	items := make([]oapi.Descriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		var schema map[string]any
		if err := json.Unmarshal(descriptor.Schema, &schema); err != nil {
			WriteProblem(w, r, fmt.Errorf("decode checker schema %s: %w", descriptor.Type, err))
			return
		}
		items = append(items, oapi.Descriptor{
			Description: descriptor.Description,
			DisplayName: descriptor.DisplayName,
			Schema:      schema,
			Type:        descriptor.Type,
		})
	}
	writeJSON(w, http.StatusOK, oapi.DescriptorList{Items: items})
}
