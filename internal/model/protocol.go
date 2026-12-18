package model

import "time"

type Command struct {
	Type    string `json:"type"`
	EntryID string `json:"entryId,omitempty"`
	ReqID   string `json:"reqId,omitempty"`
	Nonce   string `json:"nonce,omitempty"`
	TS      int64  `json:"ts"`
	Sig     string `json:"sig"`
	// Confirm 是破坏性命令（目前只有关机）的二次确认标记。
	// 网页弹窗确认后才会带上，网关和 PC 端都会各自校验一次。
	Confirm bool `json:"confirm,omitempty"`
	// Value 是数值型命令的参数，目前用于 brightness（0-100）。
	Value int `json:"value,omitempty"`
}

type StateEvent struct {
	EntryID string `json:"entryId"`
	State   State  `json:"state"`
	PID     int    `json:"pid,omitempty"`
	ReqID   string `json:"reqId,omitempty"`
	TS      int64  `json:"ts"`
	Msg     string `json:"msg,omitempty"`
	Name    string `json:"name,omitempty"`
	Kind    string `json:"kind,omitempty"`
	Icon    string `json:"icon,omitempty"`
}

type StatusEvent struct {
	Status string `json:"status"`
	TS     int64  `json:"ts"`
}

func nowUnix() int64 { return time.Now().Unix() }

func NewStateEvent(entryID string, state State, pid int, reqID, msg string) StateEvent {
	return StateEvent{
		EntryID: entryID,
		State:   state,
		PID:     pid,
		ReqID:   reqID,
		TS:      nowUnix(),
		Msg:     msg,
	}
}

func NewEntryEvent(e Entry, state State, pid int) StateEvent {
	return StateEvent{
		EntryID: e.ID,
		Name:    e.Name,
		Kind:    string(e.Kind),
		Icon:    e.Icon,
		State:   state,
		PID:     pid,
		TS:      nowUnix(),
	}
}
