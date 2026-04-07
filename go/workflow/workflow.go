package workflow

type Workflow struct {
	name          string
	description   string
	executors     map[string]Executor
	edgeGroups    []EdgeGroup
	startExecutor string
	maxIterations int
}

func (w *Workflow) Name() string { return w.name }
