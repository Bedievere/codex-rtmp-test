package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type FFmpegProcess struct {
	Cmd     *exec.Cmd
	LogPath string
}

func (p *FFmpegProcess) Start() error {
	if p.Cmd == nil {
		return fmt.Errorf("nil cmd")
	}
	return p.Cmd.Start()
}

func (p *FFmpegProcess) Stop() {
	if p.Cmd == nil || p.Cmd.Process == nil {
		return
	}
	_ = p.Cmd.Process.Kill()
}

func buildHubMainCommand(cfg Config, inputURL string, fifoOutputs []string, logPath string) (*FFmpegProcess, error) {
	if len(fifoOutputs) == 0 {
		return nil, fmt.Errorf("no fifo outputs")
	}
	teeOutputs := make([]string, 0, len(fifoOutputs))
	for _, out := range fifoOutputs {
		teeOutputs = append(teeOutputs, fmt.Sprintf("[f=mpegts]%s", out))
	}
	teeArg := strings.Join(teeOutputs, "|")

	fallbackVideo := "color=c=black:s=1280x720:r=30"
	fallbackAudio := "anullsrc=channel_layout=stereo:sample_rate=48000"

	filter := strings.Join([]string{
		"[2:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2,format=yuv420p,setsar=1,setpts=PTS-STARTPTS[v1]",
		"[2:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asetpts=PTS-STARTPTS[a1]",
		"[0:v]format=yuv420p,setsar=1,setpts=PTS-STARTPTS[v0]",
		"[1:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asetpts=PTS-STARTPTS[a0]",
		"[v0][v1]streamselect=inputs=2:map=1[vsel]",
		"[a0][a1]astreamselect=inputs=2:map=1[asel]",
	}, ";")

	args := []string{
		"-hide_banner", "-loglevel", "info",
		"-f", "lavfi", "-i", fallbackVideo,
		"-f", "lavfi", "-i", fallbackAudio,
		"-thread_queue_size", "1024", "-i", inputURL,
		"-filter_complex", filter,
		"-map", "[vsel]", "-map", "[asel]",
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-g", "60", "-keyint_min", "60", "-b:v", "3000k", "-maxrate", "3000k", "-bufsize", "6000k",
		"-c:a", "aac", "-b:a", "128k", "-ar", "48000",
		"-f", "tee", teeArg,
	}

	cmd := exec.Command(cfg.FfmpegBin, args...)
	if err := attachLog(cmd, logPath); err != nil {
		return nil, err
	}

	return &FFmpegProcess{Cmd: cmd, LogPath: logPath}, nil
}

func buildHubFallbackCommand(cfg Config, fifoOutputs []string, logPath string) (*FFmpegProcess, error) {
	if len(fifoOutputs) == 0 {
		return nil, fmt.Errorf("no fifo outputs")
	}
	teeOutputs := make([]string, 0, len(fifoOutputs))
	for _, out := range fifoOutputs {
		teeOutputs = append(teeOutputs, fmt.Sprintf("[f=mpegts]%s", out))
	}
	teeArg := strings.Join(teeOutputs, "|")

	fallbackVideo := "color=c=black:s=1280x720:r=30"
	fallbackAudio := "anullsrc=channel_layout=stereo:sample_rate=48000"

	args := []string{
		"-hide_banner", "-loglevel", "info",
		"-f", "lavfi", "-i", fallbackVideo,
		"-f", "lavfi", "-i", fallbackAudio,
		"-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-g", "60", "-keyint_min", "60", "-b:v", "3000k", "-maxrate", "3000k", "-bufsize", "6000k",
		"-c:a", "aac", "-b:a", "128k", "-ar", "48000",
		"-f", "tee", teeArg,
	}

	cmd := exec.Command(cfg.FfmpegBin, args...)
	if err := attachLog(cmd, logPath); err != nil {
		return nil, err
	}

	return &FFmpegProcess{Cmd: cmd, LogPath: logPath}, nil
}

func buildOutputSwitcherCommand(cfg Config, inputFifos []string, outputRtmp string, zmqVideoAddr string, zmqAudioAddr string, logPath string) (*FFmpegProcess, error) {
	if len(inputFifos) == 0 {
		return nil, fmt.Errorf("no input fifos")
	}
	args := []string{
		"-hide_banner", "-loglevel", "info",
	}
	for _, fifo := range inputFifos {
		args = append(args, "-thread_queue_size", "1024", "-fflags", "+genpts", "-i", fifo)
	}

	filter := buildSwitcherFilter(len(inputFifos), zmqVideoAddr, zmqAudioAddr)
	args = append(args,
		"-filter_complex", filter,
		"-map", "[vout]", "-map", "[aout]",
		"-c:v", "libx264", "-preset", "veryfast", "-tune", "zerolatency",
		"-g", "60", "-keyint_min", "60", "-b:v", "3000k", "-maxrate", "3000k", "-bufsize", "6000k",
		"-c:a", "aac", "-b:a", "128k", "-ar", "48000",
		"-f", "flv", outputRtmp,
	)

	cmd := exec.Command(cfg.FfmpegBin, args...)
	if err := attachLog(cmd, logPath); err != nil {
		return nil, err
	}

	return &FFmpegProcess{Cmd: cmd, LogPath: logPath}, nil
}

func buildSwitcherFilter(numInputs int, zmqVideoAddr, zmqAudioAddr string) string {
	parts := make([]string, 0, numInputs*2+4)
	for i := 0; i < numInputs; i++ {
		parts = append(parts,
			fmt.Sprintf("[%d:v]scale=1280:720:force_original_aspect_ratio=decrease,pad=1280:720:(ow-iw)/2:(oh-ih)/2,format=yuv420p,setsar=1,setpts=PTS-STARTPTS[v%d]", i, i),
		)
		parts = append(parts,
			fmt.Sprintf("[%d:a]aformat=sample_fmts=fltp:sample_rates=48000:channel_layouts=stereo,asetpts=PTS-STARTPTS[a%d]", i, i),
		)
	}

	vInputs := ""
	aInputs := ""
	for i := 0; i < numInputs; i++ {
		vInputs += fmt.Sprintf("[v%d]", i)
		aInputs += fmt.Sprintf("[a%d]", i)
	}
	parts = append(parts, fmt.Sprintf("%sstreamselect@vs=inputs=%d:map=0[vsel]", vInputs, numInputs))
	parts = append(parts, fmt.Sprintf("%sastreamselect@as=inputs=%d:map=0[asel]", aInputs, numInputs))

	parts = append(parts, fmt.Sprintf("[vsel]zmq=bind_address=%s[vout]", escapeFilterValue(zmqVideoAddr)))
	parts = append(parts, fmt.Sprintf("[asel]azmq=bind_address=%s[aout]", escapeFilterValue(zmqAudioAddr)))

	return strings.Join(parts, ";")
}

func attachLog(cmd *exec.Cmd, logPath string) error {
	if logPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	cmd.Stdout = f
	cmd.Stderr = f
	return nil
}

func escapeFilterValue(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", ":", "\\\\:")
	return replacer.Replace(value)
}
