package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
)

type Manager struct {
	cfg      Config
	hub      *Hub
	mu       sync.RWMutex
	sessions map[string]*SessionState
	nextZmqPort int
}

type SessionState struct {
	session        *Session
	sourceHubs     map[string]*SourceHubState
	outputSwitches map[string]*OutputSwitchState
	fifoMap        map[string]map[string]string
	fifoHolds      []*os.File
	stopCh         chan struct{}
}

type SourceHubState struct {
	sourceID    string
	fifoOutputs []string
	mode        string
	proc        *FFmpegProcess
	monitorStop chan struct{}
	recovering  bool
	downAt      time.Time
	failCount   int
	successCount int
}

type OutputSwitchState struct {
	outputID     string
	inputFifos   []string
	zmqVideoAddr string
	zmqAudioAddr string
	proc         *FFmpegProcess
}

func NewManager(cfg Config, hub *Hub) *Manager {
	return &Manager{
		cfg:      cfg,
		hub:      hub,
		sessions: make(map[string]*SessionState),
		nextZmqPort: cfg.ZmqBasePort,
	}
}

func (m *Manager) CreateSession(req CreateSessionRequest) (*Session, error) {
	if len(req.Sources) == 0 || len(req.Outputs) == 0 {
		return nil, errors.New("sources and outputs required")
	}

	policy := Policy{
		AutoSwitch:       true,
		AutoFailback:     true,
		RetryScheduleSec: []int{10, 20, 40},
		MaxRecoverySec:   60,
	}
	if req.Policy != nil {
		policy = *req.Policy
		if len(policy.RetryScheduleSec) == 0 {
			policy.RetryScheduleSec = []int{10, 20, 40}
		}
		if policy.MaxRecoverySec == 0 {
			policy.MaxRecoverySec = 60
		}
	}

	sessionID := "sw_" + uuid.NewString()
	createdAt := time.Now()

	sources := make([]*Source, 0, len(req.Sources))
	for _, src := range req.Sources {
		if src.Name == "" || src.InputURL == "" {
			return nil, errors.New("source name and inputUrl required")
		}
		streamName := src.StreamName
		if streamName == "" {
			streamName = src.Name
		}
		srcID := "src_" + uuid.NewString()
		webrtc := WebRTCInfo{
			WhepUrl: buildWhepURL(m.cfg, streamName),
			App:     m.cfg.SrsApp,
			Stream:  streamName,
		}
		sources = append(sources, &Source{
			ID:         srcID,
			Name:       src.Name,
			InputURL:   src.InputURL,
			StreamName: streamName,
			Priority:   src.Priority,
			Status:     "up",
			RetryCount: 0,
			UpdatedAt:  createdAt,
			WebRTC:     webrtc,
		})
	}

	sourceOrder := make([]*Source, len(sources))
	copy(sourceOrder, sources)
	sort.SliceStable(sourceOrder, func(i, j int) bool {
		if sourceOrder[i].Priority == sourceOrder[j].Priority {
			return sourceOrder[i].Name < sourceOrder[j].Name
		}
		if sourceOrder[i].Priority == 0 {
			return false
		}
		if sourceOrder[j].Priority == 0 {
			return true
		}
		return sourceOrder[i].Priority < sourceOrder[j].Priority
	})
	orderIDs := make([]string, 0, len(sourceOrder))
	for _, s := range sourceOrder {
		orderIDs = append(orderIDs, s.ID)
	}

	outputs := make([]*Output, 0, len(req.Outputs))
	for _, out := range req.Outputs {
		if out.Name == "" {
			return nil, errors.New("output name required")
		}
		outID := "out_" + uuid.NewString()
		streamName := "out_" + outID
		outputs = append(outputs, &Output{
			ID:             outID,
			Name:           out.Name,
			ActiveSourceID: orderIDs[0],
			Status:         "active",
			RtmpUrl:        fmt.Sprintf("%s/%s", m.cfg.SrsRtmpBase, streamName),
			Preview: WebRTCInfo{
				WhepUrl: buildWhepURL(m.cfg, streamName),
				App:     m.cfg.SrsApp,
				Stream:  streamName,
			},
			UpdatedAt: createdAt,
		})
	}

	session := &Session{
		ID:          sessionID,
		Name:        req.Name,
		Status:      "active",
		Policy:      policy,
		Sources:     sources,
		Outputs:     outputs,
		CreatedAt:   createdAt,
		UpdatedAt:   createdAt,
		SourceOrder: orderIDs,
	}

	state := &SessionState{
		session:        session,
		sourceHubs:     make(map[string]*SourceHubState),
		outputSwitches: make(map[string]*OutputSwitchState),
		fifoMap:        make(map[string]map[string]string),
		stopCh:         make(chan struct{}),
	}

	if err := m.prepareFifos(state); err != nil {
		return nil, err
	}
	if err := m.startOutputSwitchers(state); err != nil {
		m.cleanupSession(state)
		return nil, err
	}
	if err := m.startSourceHubs(state); err != nil {
		m.cleanupSession(state)
		return nil, err
	}

	m.mu.Lock()
	m.sessions[sessionID] = state
	m.mu.Unlock()

	m.broadcast(Event{Type: "session.created", SessionID: sessionID, Payload: session, TS: time.Now()})
	return session, nil
}

func (m *Manager) ListSessions() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	result := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		result = append(result, s.session)
	}
	return result
}

func (m *Manager) GetSession(id string) (*Session, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	state, ok := m.sessions[id]
	if !ok {
		return nil, false
	}
	return state.session, true
}

func (m *Manager) DeleteSession(id string) error {
	m.mu.Lock()
	state, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return errors.New("not found")
	}
	delete(m.sessions, id)
	m.mu.Unlock()

	m.cleanupSession(state)
	m.broadcast(Event{Type: "session.deleted", SessionID: id, Payload: map[string]string{"id": id}, TS: time.Now()})
	return nil
}

func (m *Manager) SwitchOutput(sessionID, outputID, sourceID, reason string) error {
	m.mu.RLock()
	state, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok {
		return errors.New("session not found")
	}

	idx := indexOf(state.session.SourceOrder, sourceID)
	if idx == -1 {
		return errors.New("source not found")
	}

	switcher, ok := state.outputSwitches[outputID]
	if !ok {
		return errors.New("output not found")
	}

	if err := sendZmqCommand(switcher.zmqVideoAddr, fmt.Sprintf("streamselect@vs map %d", idx)); err != nil {
		return err
	}
	if err := sendZmqCommand(switcher.zmqAudioAddr, fmt.Sprintf("astreamselect@as map %d", idx)); err != nil {
		return err
	}

	m.mu.Lock()
	for _, out := range state.session.Outputs {
		if out.ID == outputID {
			out.ActiveSourceID = sourceID
			out.UpdatedAt = time.Now()
			break
		}
	}
	m.mu.Unlock()

	payload := map[string]interface{}{
		"outputId":    outputID,
		"sourceId":    sourceID,
		"reason":      reason,
		"sourceIndex": idx,
	}
	m.broadcast(Event{Type: "output.switched", SessionID: sessionID, Payload: payload, TS: time.Now()})
	return nil
}

func (m *Manager) UpdateSourceStatus(sessionID, sourceID, status, errMsg string, manual bool) error {
	m.mu.RLock()
	state, ok := m.sessions[sessionID]
	m.mu.RUnlock()
	if !ok {
		return errors.New("session not found")
	}

	m.mu.Lock()
	var src *Source
	for _, s := range state.session.Sources {
		if s.ID == sourceID {
			src = s
			break
		}
	}
	if src == nil {
		m.mu.Unlock()
		return errors.New("source not found")
	}
	if status != "" {
		src.Status = status
	}
	if errMsg != "" {
		src.LastError = errMsg
	}
	src.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.broadcast(Event{Type: "source.status", SessionID: sessionID, Payload: src, TS: time.Now()})

	if manual {
		if status == "up" {
			m.restartHubMain(state, sourceID)
			if state.session.Policy.AutoFailback {
				m.autoFailback(state, sourceID)
			}
		}
		if status == "down" || status == "failed" {
			m.restartHubFallback(state, sourceID)
			if state.session.Policy.AutoSwitch {
				m.autoSwitchAway(state, sourceID)
			}
		}
	}

	return nil
}

func (m *Manager) StopAll() {
	m.mu.RLock()
	sessions := make([]*SessionState, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.RUnlock()

	for _, s := range sessions {
		m.cleanupSession(s)
	}
}

func (m *Manager) prepareFifos(state *SessionState) error {
	for _, src := range state.session.Sources {
		state.fifoMap[src.ID] = make(map[string]string)
	}

	for _, src := range state.session.Sources {
		for _, out := range state.session.Outputs {
			fifoPath := filepath.Join(m.cfg.FifoDir, state.session.ID, src.ID, fmt.Sprintf("%s.ts", out.ID))
			if err := os.MkdirAll(filepath.Dir(fifoPath), 0o755); err != nil {
				return err
			}
			_ = os.Remove(fifoPath)
			if err := syscall.Mkfifo(fifoPath, 0o666); err != nil {
				return err
			}
			fifoHold, err := os.OpenFile(fifoPath, os.O_RDWR, 0)
			if err != nil {
				for _, f := range state.fifoHolds {
					_ = f.Close()
				}
				state.fifoHolds = nil
				return err
			}
			state.fifoHolds = append(state.fifoHolds, fifoHold)
			state.fifoMap[src.ID][out.ID] = fifoPath
		}
	}
	return nil
}

func (m *Manager) startOutputSwitchers(state *SessionState) error {
	for _, out := range state.session.Outputs {
		inputFifos := make([]string, 0, len(state.session.SourceOrder))
		for _, srcID := range state.session.SourceOrder {
			fifo := state.fifoMap[srcID][out.ID]
			inputFifos = append(inputFifos, fifo)
		}
		zmqVideo, zmqAudio := m.allocateZmqPorts()
		logPath := filepath.Join(m.cfg.RunDir, state.session.ID, "outputs", out.ID+".log")
		proc, err := buildOutputSwitcherCommand(m.cfg, inputFifos, out.RtmpUrl, zmqVideo, zmqAudio, logPath)
		if err != nil {
			return err
		}
		if err := proc.Start(); err != nil {
			return err
		}

		state.outputSwitches[out.ID] = &OutputSwitchState{
			outputID:     out.ID,
			inputFifos:   inputFifos,
			zmqVideoAddr: zmqVideo,
			zmqAudioAddr: zmqAudio,
			proc:         proc,
		}
		go m.monitorOutputSwitch(state, out.ID, proc)
		m.broadcast(Event{Type: "output.started", SessionID: state.session.ID, Payload: map[string]string{"outputId": out.ID}, TS: time.Now()})
	}
	return nil
}

func (m *Manager) startSourceHubs(state *SessionState) error {
	for _, src := range state.session.Sources {
		fifoOutputs := make([]string, 0, len(state.session.Outputs))
		for _, out := range state.session.Outputs {
			fifoOutputs = append(fifoOutputs, state.fifoMap[src.ID][out.ID])
		}

		logPath := filepath.Join(m.cfg.RunDir, state.session.ID, "sources", src.ID+".log")
		proc, err := buildHubMainCommand(m.cfg, src.InputURL, fifoOutputs, logPath)
		if err != nil {
			return err
		}
		if err := proc.Start(); err != nil {
			return err
		}

		hubState := &SourceHubState{
			sourceID:    src.ID,
			fifoOutputs: fifoOutputs,
			mode:        "main",
			proc:        proc,
			monitorStop: make(chan struct{}),
		}
		state.sourceHubs[src.ID] = hubState
		m.broadcast(Event{Type: "source.started", SessionID: state.session.ID, Payload: map[string]string{"sourceId": src.ID}, TS: time.Now()})

		go m.monitorSource(state, src.ID)
	}
	return nil
}

func (m *Manager) monitorSource(state *SessionState, sourceID string) {
	interval := time.Duration(m.cfg.ProbeInterval) * time.Second

	for {
		select {
		case <-state.stopCh:
			return
		case <-time.After(interval):
		}

		src := m.getSource(state, sourceID)
		if src == nil {
			continue
		}
		if src.Status == "disabled" {
			continue
		}

		ok := probeSource(m.cfg, src.InputURL)
		hub := state.sourceHubs[sourceID]
		if ok {
			hub.successCount++
			hub.failCount = 0
		} else {
			hub.failCount++
			hub.successCount = 0
		}

		if ok {
			if src.Status == "down" || src.Status == "recovering" || src.Status == "failed" {
				m.setSourceStatus(state, sourceID, "up", "")
				m.restartHubMain(state, sourceID)
				if state.session.Policy.AutoFailback {
					m.autoFailback(state, sourceID)
				}
			}
			continue
		}

		if hub.failCount >= m.cfg.FailThreshold && src.Status == "up" {
			hub.downAt = time.Now()
			m.setSourceStatus(state, sourceID, "down", "probe failed")
			m.restartHubFallback(state, sourceID)
			if state.session.Policy.AutoSwitch {
				m.autoSwitchAway(state, sourceID)
			}
			go m.runRecovery(state, sourceID)
		}
	}
}

func (m *Manager) runRecovery(state *SessionState, sourceID string) {
	hub := state.sourceHubs[sourceID]
	if hub.recovering {
		return
	}
	hub.recovering = true
	defer func() { hub.recovering = false }()

	m.setSourceStatus(state, sourceID, "recovering", "")
	start := time.Now()

	for i, waitSec := range state.session.Policy.RetryScheduleSec {
		if time.Since(start) > time.Duration(state.session.Policy.MaxRecoverySec)*time.Second {
			break
		}
		select {
		case <-state.stopCh:
			return
		case <-time.After(time.Duration(waitSec) * time.Second):
		}

		src := m.getSource(state, sourceID)
		if src == nil {
			return
		}
		ok := probeSource(m.cfg, src.InputURL)
		m.mu.Lock()
		src.RetryCount = i + 1
		src.UpdatedAt = time.Now()
		m.mu.Unlock()

		if ok {
			m.setSourceStatus(state, sourceID, "up", "")
			m.restartHubMain(state, sourceID)
			if state.session.Policy.AutoFailback {
				m.autoFailback(state, sourceID)
			}
			return
		}
	}

	m.setSourceStatus(state, sourceID, "failed", "recovery exceeded")
	m.restartHubFallback(state, sourceID)
}

func (m *Manager) autoSwitchAway(state *SessionState, downSourceID string) {
	for _, out := range state.session.Outputs {
		if out.ActiveSourceID != downSourceID {
			continue
		}
		target := m.findBestSource(state, downSourceID)
		if target == "" || target == downSourceID {
			continue
		}
		_ = m.SwitchOutput(state.session.ID, out.ID, target, "auto_failover")
	}
}

func (m *Manager) autoFailback(state *SessionState, upSourceID string) {
	preferred := state.session.SourceOrder[0]
	if preferred != upSourceID {
		return
	}
	for _, out := range state.session.Outputs {
		if out.ActiveSourceID == upSourceID {
			continue
		}
		_ = m.SwitchOutput(state.session.ID, out.ID, upSourceID, "auto_failback")
	}
}

func (m *Manager) findBestSource(state *SessionState, exclude string) string {
	for _, id := range state.session.SourceOrder {
		if id == exclude {
			continue
		}
		src := m.getSource(state, id)
		if src == nil {
			continue
		}
		if src.Status == "up" {
			return id
		}
	}
	return ""
}

func (m *Manager) restartHubMain(state *SessionState, sourceID string) {
	hub := state.sourceHubs[sourceID]
	if hub == nil {
		return
	}
	source := m.getSource(state, sourceID)
	if source == nil {
		return
	}
	if hub.proc != nil {
		hub.proc.Stop()
	}
	logPath := filepath.Join(m.cfg.RunDir, state.session.ID, "sources", sourceID+".log")
	proc, err := buildHubMainCommand(m.cfg, source.InputURL, hub.fifoOutputs, logPath)
	if err != nil {
		return
	}
	_ = proc.Start()
	hub.proc = proc
	hub.mode = "main"
	m.broadcast(Event{Type: "source.hub", SessionID: state.session.ID, Payload: map[string]string{"sourceId": sourceID, "mode": "main"}, TS: time.Now()})
}

func (m *Manager) restartHubFallback(state *SessionState, sourceID string) {
	hub := state.sourceHubs[sourceID]
	if hub == nil {
		return
	}
	if hub.proc != nil {
		hub.proc.Stop()
	}
	logPath := filepath.Join(m.cfg.RunDir, state.session.ID, "sources", sourceID+".log")
	proc, err := buildHubFallbackCommand(m.cfg, hub.fifoOutputs, logPath)
	if err != nil {
		return
	}
	_ = proc.Start()
	hub.proc = proc
	hub.mode = "fallback"
	m.broadcast(Event{Type: "source.hub", SessionID: state.session.ID, Payload: map[string]string{"sourceId": sourceID, "mode": "fallback"}, TS: time.Now()})
}

func (m *Manager) cleanupSession(state *SessionState) {
	close(state.stopCh)
	for _, out := range state.outputSwitches {
		if out.proc != nil {
			out.proc.Stop()
		}
	}
	for _, hub := range state.sourceHubs {
		if hub.proc != nil {
			hub.proc.Stop()
		}
	}
	for _, f := range state.fifoHolds {
		_ = f.Close()
	}
	state.fifoHolds = nil
	for _, outputs := range state.fifoMap {
		for _, fifo := range outputs {
			_ = os.Remove(fifo)
		}
	}
	_ = os.RemoveAll(filepath.Join(m.cfg.FifoDir, state.session.ID))
	_ = os.RemoveAll(filepath.Join(m.cfg.RunDir, state.session.ID))
}

func (m *Manager) broadcast(evt Event) {
	if m.hub == nil {
		return
	}
	m.hub.Broadcast(evt)
}

func (m *Manager) getSource(state *SessionState, sourceID string) *Source {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range state.session.Sources {
		if s.ID == sourceID {
			return s
		}
	}
	return nil
}

func (m *Manager) setSourceStatus(state *SessionState, sourceID, status, errMsg string) {
	m.mu.Lock()
	var source *Source
	for _, s := range state.session.Sources {
		if s.ID == sourceID {
			s.Status = status
			s.LastError = errMsg
			s.UpdatedAt = time.Now()
			source = s
			break
		}
	}
	m.mu.Unlock()
	m.broadcast(Event{Type: "source.status", SessionID: state.session.ID, Payload: source, TS: time.Now()})
}

func (m *Manager) allocateZmqPorts() (string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	video := fmt.Sprintf("tcp://127.0.0.1:%d", m.nextZmqPort)
	audio := fmt.Sprintf("tcp://127.0.0.1:%d", m.nextZmqPort+1)
	m.nextZmqPort += 2
	return video, audio
}

func (m *Manager) monitorOutputSwitch(state *SessionState, outputID string, proc *FFmpegProcess) {
	if proc == nil || proc.Cmd == nil {
		return
	}
	err := proc.Cmd.Wait()
	if err != nil {
		log.Printf("output switcher exited: output=%s err=%v", outputID, err)
	} else {
		log.Printf("output switcher exited: output=%s", outputID)
	}

	select {
	case <-state.stopCh:
		return
	default:
	}

	m.restartOutputSwitcher(state, outputID)
}

func (m *Manager) restartOutputSwitcher(state *SessionState, outputID string) {
	switcher := state.outputSwitches[outputID]
	if switcher == nil {
		return
	}

	var out *Output
	for _, o := range state.session.Outputs {
		if o.ID == outputID {
			out = o
			break
		}
	}
	if out == nil {
		return
	}

	logPath := filepath.Join(m.cfg.RunDir, state.session.ID, "outputs", outputID+".log")
	proc, err := buildOutputSwitcherCommand(m.cfg, switcher.inputFifos, out.RtmpUrl, switcher.zmqVideoAddr, switcher.zmqAudioAddr, logPath)
	if err != nil {
		log.Printf("output switcher rebuild failed: output=%s err=%v", outputID, err)
		return
	}
	if err := proc.Start(); err != nil {
		log.Printf("output switcher restart failed: output=%s err=%v", outputID, err)
		return
	}

	switcher.proc = proc
	go m.monitorOutputSwitch(state, outputID, proc)
	m.restoreOutputSelection(state, out, switcher)
}

func (m *Manager) restoreOutputSelection(state *SessionState, out *Output, switcher *OutputSwitchState) {
	if out == nil || switcher == nil {
		return
	}
	idx := indexOf(state.session.SourceOrder, out.ActiveSourceID)
	if idx < 0 {
		idx = 0
	}
	for i := 0; i < 5; i++ {
		videoErr := sendZmqCommand(switcher.zmqVideoAddr, fmt.Sprintf("streamselect@vs map %d", idx))
		audioErr := sendZmqCommand(switcher.zmqAudioAddr, fmt.Sprintf("astreamselect@as map %d", idx))
		if videoErr == nil && audioErr == nil {
			return
		}
		log.Printf("output switcher restore retry: output=%s try=%d vErr=%v aErr=%v", out.ID, i+1, videoErr, audioErr)
		time.Sleep(200 * time.Millisecond)
	}
}

func indexOf(list []string, target string) int {
	for i, v := range list {
		if v == target {
			return i
		}
	}
	return -1
}

func buildWhepURL(cfg Config, streamName string) string {
	return fmt.Sprintf("%s?app=%s&stream=%s", cfg.SrsWhepBase, cfg.SrsApp, streamName)
}

func probeSource(cfg Config, inputURL string) bool {
	cmd := execCommand(cfg.FfprobeBin,
		"-v", "error",
		"-rw_timeout", "3000000",
		"-show_entries", "stream=codec_type",
		"-of", "json",
		inputURL,
	)
	if cmd == nil {
		return false
	}
	if err := cmd.Run(); err != nil {
		return false
	}
	return true
}

func execCommand(bin string, args ...string) *exec.Cmd {
	cmd := exec.Command(bin, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd
}

func sendZmqCommand(addr, message string) error {
	sock, err := newZmqSocket(addr)
	if err != nil {
		return err
	}
	defer sock.Close()
	if _, err := sock.Send(message, 0); err != nil {
		return err
	}
	_, err = sock.Recv(0)
	return err
}

func newZmqSocket(addr string) (zmqSocket, error) {
	return newZmq(addr)
}

// wrapper for zmq to keep it in one file

type zmqSocket interface {
	Send(msg string, flags zmqFlags) (int, error)
	Recv(flags zmqFlags) (string, error)
	Close() error
}

func newZmq(addr string) (*zmqReqSocket, error) {
	sock, err := newZmqReqSocket(addr)
	if err != nil {
		return nil, err
	}
	return sock, nil
}

// implemented in zmq.go
