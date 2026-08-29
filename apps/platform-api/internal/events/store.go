package events

import "context"

type Store interface {
	Append(context.Context, Event) (Event, error)
	List(context.Context, Filter) (Page, error)
	ListUnresolvedChanges(context.Context, int) ([]Event, error)
	RecordObservation(context.Context, Observation) ([]Event, error)
	RecordDeletion(context.Context, Subject, string) (Event, error)
	Health(context.Context) error
	Close()
}

type Condition struct {
	Type, Status, Reason, Message string
	ObservedGeneration            int64
	TransitionTime                string
}
type Observation struct {
	Subject    Subject
	Generation int64
	Phase      string
	Conditions []Condition
	ObservedAt string
}

type ChangeState string

const (
	ChangeAwaitingMerge ChangeState = "awaiting-merge"
	ChangeMerged        ChangeState = "merged"
	ChangeRejected      ChangeState = "rejected"
	ChangeFailed        ChangeState = "failed"
)

type ChangeInspector interface {
	InspectChange(context.Context, string) (ChangeState, error)
}
