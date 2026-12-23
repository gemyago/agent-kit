package agentgoal

import "encoding/json"

type journalEntry struct {
	Round      int      `json:"round"`
	Attempt    int      `json:"attempt"`
	Role       string   `json:"role"`
	Time       string   `json:"time"`
	Outcome    string   `json:"outcome"`
	Summary    string   `json:"summary"`
	References []string `json:"references,omitempty"`
}

type inFlight struct {
	Role      string `json:"role"`
	Round     int    `json:"round"`
	Attempt   int    `json:"attempt"`
	Prefix    string `json:"prefix"`
	PrePrompt bool   `json:"pre_prompt,omitempty"`
}

type goalState struct {
	Version    int             `json:"version"`
	ID         string          `json:"id"`
	Status     string          `json:"status"`
	Phase      string          `json:"phase"`
	Reason     string          `json:"reason,omitempty"`
	Round      int             `json:"round"`
	Attempt    int             `json:"attempt"`
	Assignment json.RawMessage `json:"assignment,omitempty"`
	Report     json.RawMessage `json:"report,omitempty"`
	Findings   json.RawMessage `json:"findings,omitempty"`
	InFlight   *inFlight       `json:"in_flight,omitempty"`
	Reconcile  bool            `json:"reconcile,omitempty"`
	Journal    []journalEntry  `json:"journal"`
}

type roleConfig struct {
	Command         []string `json:"command"`
	Mode            string   `json:"mode"`
	Adapter         string   `json:"adapter"`
	Model           string   `json:"model"`
	ReasoningEffort string   `json:"reasoning_effort"`
	Timeout         int      `json:"timeout_seconds"`
}

type config struct {
	Agent struct {
		ACP []string `json:"acp"`
	} `json:"agent"`
	Planner roleConfig `json:"planner"`
	Worker  roleConfig `json:"worker"`
	Guard   roleConfig `json:"guard"`
}

type roleResult struct {
	Outcome    string          `json:"outcome"`
	Summary    string          `json:"summary"`
	Reason     string          `json:"reason"`
	Assignment json.RawMessage `json:"assignment"`
	Evidence   json.RawMessage `json:"evidence"`
	Artifacts  []string        `json:"artifacts"`
}
