package skills

import (
	"context"

	af "github.com/microsoft/agent-framework/go"
)

// Skill bundles a name, description, system instructions, and tools into a reusable unit.
type Skill struct {
	Name         string
	Description  string
	Instructions string
	Tools        []*af.FunctionTool
}

// SkillOption configures a Skill.
type SkillOption func(*Skill)

// WithSkillDescription sets the description on the skill.
func WithSkillDescription(desc string) SkillOption {
	return func(s *Skill) {
		s.Description = desc
	}
}

// WithInstructions sets the system instructions on the skill.
func WithInstructions(instructions string) SkillOption {
	return func(s *Skill) {
		s.Instructions = instructions
	}
}

// WithSkillTools appends tools to the skill.
func WithSkillTools(tools ...*af.FunctionTool) SkillOption {
	return func(s *Skill) {
		s.Tools = append(s.Tools, tools...)
	}
}

// NewSkill creates a new Skill with the given name and options.
func NewSkill(name string, opts ...SkillOption) *Skill {
	s := &Skill{Name: name}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SkillsProvider is a ContextProvider that injects skill instructions and tools
// into the SessionContext before each agent run.
type SkillsProvider struct {
	skills []*Skill
}

// NewSkillsProvider creates a SkillsProvider with the given skills.
func NewSkillsProvider(skills ...*Skill) *SkillsProvider {
	return &SkillsProvider{skills: skills}
}

// BeforeRun injects each skill's instructions and tools into the SessionContext.
func (p *SkillsProvider) BeforeRun(_ context.Context, _ af.Agent, _ *af.AgentSession, sc *af.SessionContext) error {
	for _, skill := range p.skills {
		if skill.Instructions != "" {
			sc.Instructions = append(sc.Instructions, skill.Instructions)
		}
		sc.Tools = append(sc.Tools, skill.Tools...)
	}
	return nil
}

// AfterRun is a no-op; skills have no post-run behaviour.
func (p *SkillsProvider) AfterRun(_ context.Context, _ af.Agent, _ *af.AgentSession, _ *af.SessionContext) error {
	return nil
}
