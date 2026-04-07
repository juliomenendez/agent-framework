package workflow

import (
	"errors"
	"fmt"
)

type Builder struct {
	name          string
	description   string
	executors     map[string]Executor
	edgeGroups    []EdgeGroup
	startID       string
	maxIterations int
}

func NewBuilder(name string) *Builder {
	return &Builder{
		name:          name,
		executors:     make(map[string]Executor),
		maxIterations: 100,
	}
}

func (b *Builder) WithDescription(desc string) *Builder {
	b.description = desc
	return b
}

func (b *Builder) WithMaxIterations(n int) *Builder {
	b.maxIterations = n
	return b
}

func (b *Builder) AddExecutor(exec Executor) *Builder {
	b.executors[exec.ID()] = exec
	return b
}

func (b *Builder) AddEdge(from, to string) *Builder {
	b.edgeGroups = append(b.edgeGroups, EdgeGroup{
		Type:  EdgeGroupSingle,
		Edges: []Edge{{From: from, To: to}},
	})
	return b
}

func (b *Builder) AddConditionalEdge(from, to string, condition EdgeCondition) *Builder {
	b.edgeGroups = append(b.edgeGroups, EdgeGroup{
		Type:  EdgeGroupSingle,
		Edges: []Edge{{From: from, To: to, Condition: condition}},
	})
	return b
}

func (b *Builder) AddFanOut(from string, targets ...string) *Builder {
	edges := make([]Edge, 0, len(targets))
	for _, to := range targets {
		edges = append(edges, Edge{From: from, To: to})
	}
	b.edgeGroups = append(b.edgeGroups, EdgeGroup{Type: EdgeGroupFanOut, Edges: edges})
	return b
}

func (b *Builder) AddFanIn(to string, sources ...string) *Builder {
	edges := make([]Edge, 0, len(sources))
	for _, from := range sources {
		edges = append(edges, Edge{From: from, To: to})
	}
	b.edgeGroups = append(b.edgeGroups, EdgeGroup{Type: EdgeGroupFanIn, Edges: edges})
	return b
}

func (b *Builder) SetStart(id string) *Builder {
	b.startID = id
	return b
}

func (b *Builder) Build() (*Workflow, error) {
	if err := b.validate(); err != nil {
		return nil, err
	}
	return &Workflow{
		name:          b.name,
		description:   b.description,
		executors:     b.executors,
		edgeGroups:    b.edgeGroups,
		startExecutor: b.startID,
		maxIterations: b.maxIterations,
	}, nil
}

func (b *Builder) validate() error {
	if b.startID == "" {
		return errors.New("workflow: start executor not set")
	}
	if _, ok := b.executors[b.startID]; !ok {
		return fmt.Errorf("workflow: start executor %q not found", b.startID)
	}

	edgeSet := make(map[string]bool)
	for _, eg := range b.edgeGroups {
		for _, e := range eg.Edges {
			if _, ok := b.executors[e.From]; !ok {
				return fmt.Errorf("workflow: edge references non-existent executor %q", e.From)
			}
			if _, ok := b.executors[e.To]; !ok {
				return fmt.Errorf("workflow: edge references non-existent executor %q", e.To)
			}
			key := e.From + "->" + e.To
			if edgeSet[key] {
				return fmt.Errorf("workflow: duplicate edge %s", key)
			}
			edgeSet[key] = true
		}
	}

	referenced := map[string]bool{b.startID: true}
	for _, eg := range b.edgeGroups {
		for _, e := range eg.Edges {
			referenced[e.From] = true
			referenced[e.To] = true
		}
	}
	for id := range b.executors {
		if !referenced[id] {
			return fmt.Errorf("workflow: orphan executor %q (not connected to any edge)", id)
		}
	}

	return nil
}
