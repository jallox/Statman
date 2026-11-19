package qa

import (
	"encoding/json"

	"statman/apps/server/internal/api/oapi"
)

// OpenAPIDocument returns the embedded OpenAPI contract decoded into generic
// JSON so contract tests can inspect it without importing internal packages.
func OpenAPIDocument() (map[string]any, error) {
	swagger, err := oapi.GetSwagger()
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(swagger)
	if err != nil {
		return nil, err
	}
	var document map[string]any
	if err := json.Unmarshal(encoded, &document); err != nil {
		return nil, err
	}
	return document, nil
}
