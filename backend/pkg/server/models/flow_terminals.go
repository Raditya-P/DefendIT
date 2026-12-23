package models

import "time"

// FlowTerminal is a terminal a user opened in the sandbox of a flow.
type FlowTerminal struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
}

// FlowTerminals lists the open terminals of a flow.
type FlowTerminals struct {
	Terminals      []FlowTerminal `json:"terminals"`
	SandboxRunning bool           `json:"sandbox_running"`
	Max            int            `json:"max"`
}

// OpenFlowTerminal asks for a new terminal; an empty title gets the next free number.
type OpenFlowTerminal struct {
	Title string `json:"title" binding:"max=200"`
	Cols  uint   `json:"cols"`
	Rows  uint   `json:"rows"`
}

// RenameFlowTerminal gives a terminal another title.
type RenameFlowTerminal struct {
	Title string `json:"title" binding:"required,max=200"`
}
