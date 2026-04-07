package skills_test

import (
	"context"
	"testing"

	af "github.com/microsoft/agent-framework/go"
	"github.com/microsoft/agent-framework/go/skills"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- helpers ---

func makeTool(name string) *af.FunctionTool {
	return &af.FunctionTool{
		Name:        name,
		Description: name + " description",
		InputSchema: map[string]any{"type": "object"},
		Invoke: func(_ context.Context, _ map[string]any) (string, error) {
			return "ok", nil
		},
	}
}

// --- skill creation tests ---

func TestNewSkill_Defaults(t *testing.T) {
	s := skills.NewSkill("my_skill")
	assert.Equal(t, "my_skill", s.Name)
	assert.Empty(t, s.Description)
	assert.Empty(t, s.Instructions)
	assert.Empty(t, s.Tools)
}

func TestNewSkill_WithAllOptions(t *testing.T) {
	tool := makeTool("search")
	s := skills.NewSkill("research",
		skills.WithSkillDescription("Does research"),
		skills.WithInstructions("Always cite sources."),
		skills.WithSkillTools(tool),
	)
	assert.Equal(t, "research", s.Name)
	assert.Equal(t, "Does research", s.Description)
	assert.Equal(t, "Always cite sources.", s.Instructions)
	require.Len(t, s.Tools, 1)
	assert.Equal(t, "search", s.Tools[0].Name)
}

func TestNewSkill_WithMultipleTools(t *testing.T) {
	t1, t2 := makeTool("tool_a"), makeTool("tool_b")
	s := skills.NewSkill("multi", skills.WithSkillTools(t1, t2))
	require.Len(t, s.Tools, 2)
	assert.Equal(t, "tool_a", s.Tools[0].Name)
	assert.Equal(t, "tool_b", s.Tools[1].Name)
}

// --- SkillsProvider injection tests ---

func newSessionContext() (*af.AgentSession, *af.SessionContext) {
	session := af.NewSession()
	sc := af.NewSessionContext([]af.Message{af.NewUserMessage("hello")})
	return session, sc
}

func TestSkillsProvider_BeforeRun_InjectsInstructionsAndTools(t *testing.T) {
	tool := makeTool("echo")
	s := skills.NewSkill("assistant",
		skills.WithInstructions("Be helpful."),
		skills.WithSkillTools(tool),
	)
	provider := skills.NewSkillsProvider(s)

	session, sc := newSessionContext()
	err := provider.BeforeRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	assert.Equal(t, []string{"Be helpful."}, sc.Instructions)
	require.Len(t, sc.Tools, 1)
	assert.Equal(t, "echo", sc.Tools[0].Name)
}

func TestSkillsProvider_BeforeRun_MultipleSkillsCombine(t *testing.T) {
	t1, t2 := makeTool("search"), makeTool("calc")
	s1 := skills.NewSkill("research",
		skills.WithInstructions("Cite sources."),
		skills.WithSkillTools(t1),
	)
	s2 := skills.NewSkill("math",
		skills.WithInstructions("Show your work."),
		skills.WithSkillTools(t2),
	)
	provider := skills.NewSkillsProvider(s1, s2)

	session, sc := newSessionContext()
	err := provider.BeforeRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	assert.Equal(t, []string{"Cite sources.", "Show your work."}, sc.Instructions)
	require.Len(t, sc.Tools, 2)
	assert.Equal(t, "search", sc.Tools[0].Name)
	assert.Equal(t, "calc", sc.Tools[1].Name)
}

func TestSkillsProvider_BeforeRun_SkillWithNoInstructions(t *testing.T) {
	tool := makeTool("noop")
	s := skills.NewSkill("quiet", skills.WithSkillTools(tool))
	provider := skills.NewSkillsProvider(s)

	session, sc := newSessionContext()
	err := provider.BeforeRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	// Empty instructions string must not be appended
	assert.Empty(t, sc.Instructions)
	require.Len(t, sc.Tools, 1)
}

func TestSkillsProvider_BeforeRun_SkillWithNoTools(t *testing.T) {
	s := skills.NewSkill("instructions_only",
		skills.WithInstructions("Think carefully."),
	)
	provider := skills.NewSkillsProvider(s)

	session, sc := newSessionContext()
	err := provider.BeforeRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	assert.Equal(t, []string{"Think carefully."}, sc.Instructions)
	assert.Empty(t, sc.Tools)
}

func TestSkillsProvider_AfterRun_IsNoOp(t *testing.T) {
	provider := skills.NewSkillsProvider()
	session, sc := newSessionContext()

	err := provider.AfterRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	// SessionContext unchanged after AfterRun
	assert.Empty(t, sc.Instructions)
	assert.Empty(t, sc.Tools)
}

func TestSkillsProvider_BeforeRun_DoesNotModifyExistingInstructions(t *testing.T) {
	s := skills.NewSkill("addon", skills.WithInstructions("New instruction."))
	provider := skills.NewSkillsProvider(s)

	session, sc := newSessionContext()
	sc.Instructions = []string{"Pre-existing instruction."}

	err := provider.BeforeRun(context.Background(), nil, session, sc)
	require.NoError(t, err)

	assert.Equal(t, []string{"Pre-existing instruction.", "New instruction."}, sc.Instructions)
}

func TestSkillsProvider_ImplementsContextProvider(t *testing.T) {
	// Compile-time check: SkillsProvider must satisfy af.ContextProvider
	var _ af.ContextProvider = (*skills.SkillsProvider)(nil)
}
