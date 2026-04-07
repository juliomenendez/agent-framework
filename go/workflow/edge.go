package workflow

import "context"

type EdgeCondition func(ctx context.Context, output any) (bool, error)

type Edge struct {
	From      string
	To        string
	Condition EdgeCondition
}

type EdgeGroupType string

const (
	EdgeGroupSingle     EdgeGroupType = "single"
	EdgeGroupFanOut     EdgeGroupType = "fan_out"
	EdgeGroupFanIn      EdgeGroupType = "fan_in"
	EdgeGroupSwitchCase EdgeGroupType = "switch_case"
)

type EdgeGroup struct {
	Type  EdgeGroupType
	Edges []Edge
}
