package agentframework_test

import (
	"context"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type WeatherInput struct {
	Location string `json:"location" description:"City name"`
	Unit     string `json:"unit" description:"Temperature unit"`
}

func GetWeather(ctx context.Context, input WeatherInput) (string, error) {
	return "72°F in " + input.Location, nil
}

func TestNewTool(t *testing.T) {
	t.Run("creates tool from function with correct name and schema", func(t *testing.T) {
		tool, err := af.NewTool(GetWeather)
		require.NoError(t, err)
		assert.Equal(t, "get_weather", tool.Name)
		assert.NotEmpty(t, tool.InputSchema)
		props := tool.InputSchema["properties"].(map[string]any)
		assert.Contains(t, props, "location")
		assert.Contains(t, props, "unit")
		locProp := props["location"].(map[string]any)
		assert.Equal(t, "string", locProp["type"])
		assert.Equal(t, "City name", locProp["description"])
	})

	t.Run("invokes tool with deserialized arguments", func(t *testing.T) {
		tool, err := af.NewTool(GetWeather)
		require.NoError(t, err)
		result, err := tool.Invoke(context.Background(), map[string]any{
			"location": "Seattle",
			"unit":     "fahrenheit",
		})
		require.NoError(t, err)
		assert.Equal(t, "72°F in Seattle", result)
	})

	t.Run("custom name overrides derived name", func(t *testing.T) {
		tool, err := af.NewTool(GetWeather, af.WithToolName("weather_lookup"))
		require.NoError(t, err)
		assert.Equal(t, "weather_lookup", tool.Name)
	})

	t.Run("custom description", func(t *testing.T) {
		tool, err := af.NewTool(GetWeather, af.WithToolDescription("Get weather info"))
		require.NoError(t, err)
		assert.Equal(t, "Get weather info", tool.Description)
	})

	t.Run("rejects function with wrong signature", func(t *testing.T) {
		badFunc := func() string { return "bad" }
		_, err := af.NewTool(badFunc)
		assert.Error(t, err)
	})

	t.Run("rejects non-function", func(t *testing.T) {
		_, err := af.NewTool("not a function")
		assert.Error(t, err)
	})
}

func TestToolNameDerivation(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"GetWeather", "get_weather"},
		{"DoSomethingCool", "do_something_cool"},
		{"HTTPClient", "http_client"},
		{"simpleFunc", "simple_func"},
		{"A", "a"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, af.ToSnakeCase(tt.input))
		})
	}
}
