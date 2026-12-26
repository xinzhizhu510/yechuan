// Package assist 负责写作预览、模型提案及显式采纳。正文和票据都不落入模型用量表。
package assist

import "yechuan/internal/aiadmin"

type span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type reference struct {
	Book    string `json:"bookId"`
	Node    string `json:"nodeId"`
	Source  string `json:"source"`
	Version int    `json:"version"`
	Range   *span  `json:"range,omitempty"`
}

type input struct {
	Version     int         `json:"version"`
	Action      string      `json:"action"`
	Scope       string      `json:"scope,omitempty"`
	Range       *span       `json:"range,omitempty"`
	Cursor      *int        `json:"cursor,omitempty"`
	Topic       string      `json:"topic,omitempty"`
	Template    string      `json:"template,omitempty"`
	Style       string      `json:"style,omitempty"`
	Instruction string      `json:"instruction,omitempty"`
	Notes       string      `json:"notes,omitempty"`
	Previous    string      `json:"previous,omitempty"`
	References  []reference `json:"references,omitempty"`
}

type generateRequest struct {
	Input        input  `json:"input"`
	PreviewToken string `json:"previewToken"`
	Confirmed    bool   `json:"confirmed"`
}

type preview struct {
	RedactedSource            string            `json:"redactedSource,omitempty"`
	RedactionCount            int               `json:"redactionCount"`
	InstructionRedactionCount int               `json:"instructionRedactionCount"`
	Service                   aiadmin.Available `json:"service"`
	Local                     bool              `json:"local"`
	System                    string            `json:"system"`
	Prompt                    string            `json:"prompt"`
	SourceBytes               int               `json:"sourceBytes"`
	Range                     *span             `json:"range,omitempty"`
	Token                     string            `json:"previewToken"`
	Expires                   int64             `json:"expiresAt"`
}

type candidate struct {
	Title   string   `json:"title,omitempty"`
	Summary string   `json:"summary,omitempty"`
	Body    string   `json:"body,omitempty"`
	Titles  []string `json:"titles,omitempty"`
}

type change struct {
	Index  int    `json:"index"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type proposal struct {
	RedactionCount int       `json:"redactionCount"`
	Candidate      candidate `json:"candidate"`
	Ticket         string    `json:"ticket"`
	Expires        int64     `json:"expiresAt"`
	Changes        []change  `json:"changes,omitempty"`
}

type adoption struct {
	Input      input     `json:"input"`
	Candidate  candidate `json:"candidate"`
	Ticket     string    `json:"ticket"`
	Confirmed  bool      `json:"confirmed"`
	Mode       string    `json:"mode"`
	Overwrite  bool      `json:"overwrite,omitempty"`
	UseTitle   bool      `json:"useTitle,omitempty"`
	UseSummary bool      `json:"useSummary,omitempty"`
	TitleIndex *int      `json:"titleIndex,omitempty"`
	Selected   []int     `json:"selected,omitempty"`
}

type draft struct {
	ID          string `json:"id"`
	Version     int    `json:"version"`
	UndoVersion int    `json:"undoVersion"`
	Title       string `json:"title"`
	Body        string `json:"body"`
}
