package nvueschema

import (
	"errors"
	"strings"
	"testing"
)

func TestValidator(t *testing.T) {
	min := 552.0
	validator, err := NewValidator(&Config{Type: "object", Properties: map[string]*Config{
		"mtu":     {Type: "integer", Minimum: &min},
		"profile": {Type: "string", Pattern: `^(?!none$).*$`},
		"repeat":  {Type: "string", Pattern: `^([a-z]+)-\1$`},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{
		map[string]any{"mtu": 1500.0, "profile": "fast", "repeat": "same-same"},
		map[string]any{},
	} {
		if err := validator.Validate(value); err != nil {
			t.Fatal(err)
		}
	}
	for key, value := range map[string]any{"mtu": -1.0, "profile": "none", "repeat": "same-other"} {
		input := map[string]any{key: value}
		err := validator.Validate(input)
		var invalid *ValidationError
		if !errors.As(err, &invalid) || len(invalid.Issues) == 0 {
			t.Fatalf("%s: %v", key, err)
		}
		found := false
		for _, issue := range invalid.Issues {
			if issue.Path == "/"+key && issue.Message != "" && issue.SchemaPath != "" {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing field location: %+v", invalid)
		}
		if input[key] != value {
			t.Fatal("validator mutated input")
		}
	}
	if err := validator.Validate(map[string]any{"mtu": "1500"}); err == nil {
		t.Fatal("coerced string to integer")
	}
}

func TestValidatorBadSchema(t *testing.T) {
	if _, err := NewValidator(nil); err == nil {
		t.Fatal("accepted nil schema")
	}
	if _, err := NewValidator(&Config{Type: "string", Pattern: "["}); err == nil {
		t.Fatal("accepted invalid regex")
	}
}

func TestValidateDHCPGatewayRejectsUnknownFields(t *testing.T) {
	// NVUE 5.18 models a gateway as a map keyed by IP, with a closed,
	// empty object at each address.
	parser, err := NewParser(strings.NewReader(`{
		"openapi": "3.0.2",
		"x-defs": {
			"cue-patch-schema-root-root": {
				"type": "object",
				"properties": {
					"gateway": {"$ref": "#/x-defs/schema-dhcp-server-gateways"}
				}
			},
			"schema-dhcp-server-gateways": {
				"type": "object",
				"allOf": [{
					"additionalProperties": {"$ref": "#/x-defs/schema-dhcp-server-gateway"}
				}]
			},
			"schema-dhcp-server-gateway": {
				"type": "object",
				"nullable": true,
				"x-unevaluatedProperties": false,
				"allOf": [{"$ref": "#/x-defs/schema-dhcp-server-gateway-config"}]
			},
			"schema-dhcp-server-gateway-config": {"properties": {}}
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	config, err := parser.ConfigSchema()
	if err != nil {
		t.Fatal(err)
	}
	validator, err := NewValidator(config)
	if err != nil {
		t.Fatal(err)
	}

	entry := map[string]any{}
	instance := map[string]any{"gateway": map[string]any{"10.0.20.254": entry}}
	if err := validator.Validate(instance); err != nil {
		t.Fatalf("empty gateway entry must be accepted: %v", err)
	}

	entry["type"] = "ipv4-address"
	err = validator.Validate(instance)
	var invalid *ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected a validation error for DHCP gateway type, got %v", err)
	}
	for _, issue := range invalid.Issues {
		if issue.Path == "/gateway/10.0.20.254/type" && strings.HasSuffix(issue.SchemaPath, "/unevaluatedProperties") {
			return
		}
	}
	t.Fatalf("missing unevaluated property error on DHCP gateway type: %v", invalid.Issues)
}
