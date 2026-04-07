package jsonschema_test

import (
	"testing"

	"github.com/microsoft/agent-framework/go/internal/jsonschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFromStruct(t *testing.T) {
	t.Run("simple struct with string and int", func(t *testing.T) {
		type Input struct {
			Name string `json:"name" description:"The name"`
			Age  int    `json:"age" description:"The age"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		assert.Equal(t, "object", schema["type"])
		props := schema["properties"].(map[string]any)
		nameProp := props["name"].(map[string]any)
		assert.Equal(t, "string", nameProp["type"])
		assert.Equal(t, "The name", nameProp["description"])
		ageProp := props["age"].(map[string]any)
		assert.Equal(t, "integer", ageProp["type"])
		assert.Equal(t, "The age", ageProp["description"])
		required := schema["required"].([]string)
		assert.Contains(t, required, "name")
		assert.Contains(t, required, "age")
	})

	t.Run("optional fields with pointer types", func(t *testing.T) {
		type Input struct {
			Required string  `json:"required"`
			Optional *string `json:"optional"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		required := schema["required"].([]string)
		assert.Contains(t, required, "required")
		assert.NotContains(t, required, "optional")
	})

	t.Run("bool field", func(t *testing.T) {
		type Input struct {
			Flag bool `json:"flag"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		props := schema["properties"].(map[string]any)
		assert.Equal(t, "boolean", props["flag"].(map[string]any)["type"])
	})

	t.Run("float field", func(t *testing.T) {
		type Input struct {
			Value float64 `json:"value"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		props := schema["properties"].(map[string]any)
		assert.Equal(t, "number", props["value"].(map[string]any)["type"])
	})

	t.Run("slice field", func(t *testing.T) {
		type Input struct {
			Items []string `json:"items"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		props := schema["properties"].(map[string]any)
		itemsProp := props["items"].(map[string]any)
		assert.Equal(t, "array", itemsProp["type"])
		assert.Equal(t, "string", itemsProp["items"].(map[string]any)["type"])
	})

	t.Run("uses json tag for field name", func(t *testing.T) {
		type Input struct {
			MyField string `json:"my_field"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		props := schema["properties"].(map[string]any)
		assert.Contains(t, props, "my_field")
		assert.NotContains(t, props, "MyField")
	})

	t.Run("skips fields with json dash tag", func(t *testing.T) {
		type Input struct {
			Visible string `json:"visible"`
			Hidden  string `json:"-"`
		}
		schema, err := jsonschema.FromStruct[Input]()
		require.NoError(t, err)
		props := schema["properties"].(map[string]any)
		assert.Contains(t, props, "visible")
		assert.NotContains(t, props, "Hidden")
	})
}
