package main

import "time"

type Policy struct {
	AutoSwitch       bool  `json:"autoSwitch"`
	AutoFailback     bool  `json:"autoFailback"`
	RetryScheduleSec []int `json:"retryScheduleSec"`
	MaxRecoverySec   int   `json:"maxRecoverySec"`
}

type WebRTCInfo struct {
	WhepUrl string `json:"whepUrl"`
	App     string `json:"app,omitempty"`
	Stream  string `json:"stream,omitempty"`
}

type Source struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	InputURL    string    `json:"inputUrl"`
	StreamName  string    `json:"streamName"`
	Priority    int       `json:"priority"`
	Status      string    `json:"status"`
	RetryCount  int       `json:"retryCount"`
	LastError   string    `json:"lastError,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
	WebRTC      WebRTCInfo `json:"webrtc"`
}

type Output struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ActiveSourceID string    `json:"activeSourceId"`
	Status         string    `json:"status"`
	RtmpUrl        string    `json:"rtmpUrl"`
	Preview        WebRTCInfo `json:"preview"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

type Session struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Policy     Policy    `json:"policy"`
	Sources    []*Source `json:"sources"`
	Outputs    []*Output `json:"outputs"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	SourceOrder []string `json:"-"`
}

type CreateSessionRequest struct {
	Name    string          `json:"name"`
	Policy  *Policy         `json:"policy"`
	Sources []CreateSource  `json:"sources"`
	Outputs []CreateOutput  `json:"outputs"`
}

type CreateSource struct {
	Name       string `json:"name"`
	InputURL   string `json:"inputUrl"`
	StreamName string `json:"streamName"`
	Priority   int    `json:"priority"`
}

type CreateOutput struct {
	Name string `json:"name"`
}

type SwitchRequest struct {
	OutputID string `json:"outputId"`
	SourceID string `json:"sourceId"`
	Reason   string `json:"reason"`
}

type SourceStatusRequest struct {
	Status string `json:"status"`
	Error  string `json:"error"`
}

type Event struct {
	Type      string      `json:"type"`
	SessionID string      `json:"sessionId"`
	Payload   interface{} `json:"payload"`
	TS        time.Time   `json:"ts"`
}
