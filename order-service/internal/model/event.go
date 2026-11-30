package model

// Event defines a domain event identifiable by an aggregate key.
type Event interface {
	GetId() string
}
