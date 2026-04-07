package agentframework

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"unicode"

	"github.com/microsoft/agent-framework/go/internal/jsonschema"
)

// FunctionTool represents a callable tool that an agent can invoke.
type FunctionTool struct {
	Name        string
	Description string
	InputSchema map[string]any
	Invoke      func(ctx context.Context, args map[string]any) (string, error)
}

// ToolOption configures a FunctionTool.
type ToolOption func(*FunctionTool)

// WithToolName overrides the derived tool name.
func WithToolName(name string) ToolOption {
	return func(t *FunctionTool) {
		t.Name = name
	}
}

// WithToolDescription sets the tool description.
func WithToolDescription(desc string) ToolOption {
	return func(t *FunctionTool) {
		t.Description = desc
	}
}

// NewTool creates a FunctionTool from a Go function.
// The function must have signature: func(context.Context, T) (string, error)
// where T is a struct. JSON Schema is generated from T's struct tags.
func NewTool(fn any, opts ...ToolOption) (*FunctionTool, error) {
	v := reflect.ValueOf(fn)
	t := v.Type()

	if t.Kind() != reflect.Func {
		return nil, fmt.Errorf("agentframework: NewTool expects a function, got %s", t.Kind())
	}

	if t.NumIn() != 2 {
		return nil, fmt.Errorf("agentframework: function must have exactly 2 parameters (context.Context, T), got %d", t.NumIn())
	}
	if !t.In(0).Implements(reflect.TypeOf((*context.Context)(nil)).Elem()) {
		return nil, fmt.Errorf("agentframework: first parameter must be context.Context")
	}
	inputType := t.In(1)
	if inputType.Kind() != reflect.Struct {
		return nil, fmt.Errorf("agentframework: second parameter must be a struct, got %s", inputType.Kind())
	}
	if t.NumOut() != 2 {
		return nil, fmt.Errorf("agentframework: function must return (string, error), got %d return values", t.NumOut())
	}
	if t.Out(0).Kind() != reflect.String {
		return nil, fmt.Errorf("agentframework: first return value must be string")
	}
	if !t.Out(1).Implements(reflect.TypeOf((*error)(nil)).Elem()) {
		return nil, fmt.Errorf("agentframework: second return value must be error")
	}

	schema, err := jsonschema.FromType(inputType)
	if err != nil {
		return nil, fmt.Errorf("agentframework: schema generation failed: %w", err)
	}

	fullName := runtime.FuncForPC(v.Pointer()).Name()
	parts := strings.Split(fullName, ".")
	shortName := parts[len(parts)-1]
	name := ToSnakeCase(shortName)

	tool := &FunctionTool{
		Name:        name,
		InputSchema: schema,
		Invoke: func(ctx context.Context, args map[string]any) (string, error) {
			jsonBytes, err := json.Marshal(args)
			if err != nil {
				return "", fmt.Errorf("agentframework: failed to marshal arguments: %w", err)
			}
			inputPtr := reflect.New(inputType)
			if err := json.Unmarshal(jsonBytes, inputPtr.Interface()); err != nil {
				return "", fmt.Errorf("agentframework: failed to unmarshal arguments: %w", err)
			}
			results := v.Call([]reflect.Value{
				reflect.ValueOf(ctx),
				inputPtr.Elem(),
			})
			if !results[1].IsNil() {
				return "", results[1].Interface().(error)
			}
			return results[0].String(), nil
		},
	}

	for _, opt := range opts {
		opt(tool)
	}

	return tool, nil
}

// ToSnakeCase converts CamelCase to snake_case.
func ToSnakeCase(s string) string {
	var result []rune
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := rune(s[i-1])
				if unicode.IsLower(prev) || (i+1 < len(s) && unicode.IsLower(rune(s[i+1]))) {
					result = append(result, '_')
				}
			}
			result = append(result, unicode.ToLower(r))
		} else {
			result = append(result, r)
		}
	}
	return string(result)
}
