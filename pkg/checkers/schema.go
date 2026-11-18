package checkers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

func validateSchema(schema, config json.RawMessage) error {
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("checker-schema.json", strings.NewReader(string(schema))); err != nil {
		return fmt.Errorf("load checker schema: %w", err)
	}
	compiled, err := compiler.Compile("checker-schema.json")
	if err != nil {
		return fmt.Errorf("compile checker schema: %w", err)
	}

	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return fmt.Errorf("invalid JSON config: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fmt.Errorf("invalid JSON config: multiple values")
	}
	if err := compiled.Validate(value); err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	return nil
}

func decodeConfig(config json.RawMessage, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(config))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("decode config: %w", err)
	}
	return nil
}
