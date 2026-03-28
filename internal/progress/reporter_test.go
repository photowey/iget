/*
 * Copyright © 2026-present the iget authors. All rights reserved.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package progress

import (
	"bytes"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

type fakeProgram struct {
	msgs   []tea.Msg
	onSend func(tea.Msg)
	runCh  chan struct{}
}

func (p *fakeProgram) Send(msg tea.Msg) {
	p.msgs = append(p.msgs, msg)
	if p.onSend != nil {
		p.onSend(msg)
	}
}

func (p *fakeProgram) Run() (tea.Model, error) {
	if p.runCh != nil {
		close(p.runCh)
	}
	return newStyledModel(80), nil
}

func TestReporterForwardsMessagesAndClose(t *testing.T) {
	done := make(chan struct{})
	program := &fakeProgram{
		onSend: func(msg tea.Msg) {
			if _, ok := msg.(stopMsg); ok {
				close(done)
			}
		},
	}

	r := &reporter{
		program: program,
		done:    done,
	}

	summary := Summary{Reference: "library/busybox:1.36"}
	item := Item{Label: "layer 1/1", Size: 42, IsLayer: true}

	r.Resolved(summary)
	r.ItemStarted(item, 1, 2)
	r.ItemProgress(item, 21)
	r.ItemDone(item, 2, 2, 1, 1)
	r.Close()

	if len(program.msgs) != 5 {
		t.Fatalf("len(msgs) = %d, want 5", len(program.msgs))
	}
	if _, ok := program.msgs[0].(initMsg); !ok {
		t.Fatalf("msg[0] type = %T, want initMsg", program.msgs[0])
	}
	if _, ok := program.msgs[1].(itemStartMsg); !ok {
		t.Fatalf("msg[1] type = %T, want itemStartMsg", program.msgs[1])
	}
	if _, ok := program.msgs[2].(itemProgressMsg); !ok {
		t.Fatalf("msg[2] type = %T, want itemProgressMsg", program.msgs[2])
	}
	if _, ok := program.msgs[3].(itemDoneMsg); !ok {
		t.Fatalf("msg[3] type = %T, want itemDoneMsg", program.msgs[3])
	}
	if _, ok := program.msgs[4].(stopMsg); !ok {
		t.Fatalf("msg[4] type = %T, want stopMsg", program.msgs[4])
	}
}

func TestReporterCloseHandlesNilReceiver(t *testing.T) {
	var r *reporter
	r.Close()
}

func TestNewStyledModelDefaultsWidth(t *testing.T) {
	uiModel := newStyledModel(0)
	if uiModel.width != 100 {
		t.Fatalf("width = %d, want 100", uiModel.width)
	}
	if uiModel.itemIndex == nil {
		t.Fatal("itemIndex = nil, want initialized map")
	}
}

func TestDetectTerminalWidthFallsBackForNonTerminalWriter(t *testing.T) {
	var out bytes.Buffer
	if got := detectTerminalWidth(&out); got != 100 {
		t.Fatalf("detectTerminalWidth() = %d, want 100", got)
	}
}

func TestDetectTerminalWidthUsesTerminalSizeAndFallbacks(t *testing.T) {
	originalIsTerminal := isTerminal
	originalGetTermSize := getTermSize
	t.Cleanup(func() {
		isTerminal = originalIsTerminal
		getTermSize = originalGetTermSize
	})

	file, err := os.CreateTemp(t.TempDir(), "tty")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	defer func() {
		_ = file.Close()
	}()

	isTerminal = func(fd int) bool { return true }
	getTermSize = func(fd int) (int, int, error) { return 144, 40, nil }
	if got := detectTerminalWidth(file); got != 144 {
		t.Fatalf("detectTerminalWidth() = %d, want 144", got)
	}

	getTermSize = func(fd int) (int, int, error) { return 0, 0, os.ErrInvalid }
	if got := detectTerminalWidth(file); got != 100 {
		t.Fatalf("detectTerminalWidth(error) = %d, want 100", got)
	}
}

func TestArchiveDownloadStateVariants(t *testing.T) {
	if got := archiveDownloadState("dist/archive.tar.gz", true); got != "done" {
		t.Fatalf("archiveDownloadState(done) = %q, want done", got)
	}
	if got := archiveDownloadState("dist/archive.tar.gz", false); got != "downloading" {
		t.Fatalf("archiveDownloadState(downloading) = %q, want downloading", got)
	}
	if got := archiveDownloadState("", false); got != "pending" {
		t.Fatalf("archiveDownloadState(pending) = %q, want pending", got)
	}
}

func TestComputeTableLayoutClampsWidths(t *testing.T) {
	layout := computeTableLayout(0)
	if layout.itemWidth != 12 {
		t.Fatalf("itemWidth = %d, want 12", layout.itemWidth)
	}
	if layout.downloadWidth != 11 {
		t.Fatalf("downloadWidth = %d, want 11", layout.downloadWidth)
	}
	if layout.verifyWidth != 7 {
		t.Fatalf("verifyWidth = %d, want 7", layout.verifyWidth)
	}
	if layout.progressWidth < 26 || layout.progressWidth > 46 {
		t.Fatalf("progressWidth = %d, want between 26 and 46", layout.progressWidth)
	}
	if layout.detailWidth < 16 || layout.detailWidth > 22 {
		t.Fatalf("detailWidth = %d, want between 16 and 22", layout.detailWidth)
	}
}

func TestModelUpdateHandlesLifecycleMessages(t *testing.T) {
	uiModel := newStyledModel(80)

	updated, _ := uiModel.Update(tea.WindowSizeMsg{Width: 132})
	next := updated.(model)
	if next.width != 132 {
		t.Fatalf("width = %d, want 132", next.width)
	}

	updated, _ = next.Update(initMsg{
		summary: Summary{
			Reference:    "library/busybox:1.36",
			Manifest:     "sha256:manifest",
			Platform:     "linux/amd64",
			OutputDir:    "dist/out",
			Concurrency:  4,
			TotalLayers:  1,
			TotalItems:   2,
			UniqueBlobs:  2,
			TotalBlobSum: 1024,
			Items: []Item{
				{Label: "config", Size: 128},
				{Label: "layer 1/1", Size: 896, IsLayer: true},
			},
		},
	})
	next = updated.(model)
	if !next.initialized {
		t.Fatal("initialized = false, want true")
	}
	if next.configStatus != "pending" {
		t.Fatalf("configStatus = %q, want pending", next.configStatus)
	}
	if len(next.items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(next.items))
	}

	updated, _ = next.Update(itemStartMsg{label: "config"})
	next = updated.(model)
	if next.configStatus != "downloading" {
		t.Fatalf("configStatus after start = %q, want downloading", next.configStatus)
	}

	updated, _ = next.Update(itemProgressMsg{label: "config", downloaded: 64})
	next = updated.(model)
	if next.configBytes != 64 {
		t.Fatalf("configBytes = %d, want 64", next.configBytes)
	}

	updated, _ = next.Update(itemStartMsg{label: "layer 1/1"})
	next = updated.(model)
	if next.items[0].Status != "downloading" {
		t.Fatalf("layer status after start = %q, want downloading", next.items[0].Status)
	}

	updated, _ = next.Update(itemProgressMsg{label: "layer 1/1", downloaded: 512})
	next = updated.(model)
	if next.items[0].Downloaded != 512 {
		t.Fatalf("layer downloaded = %d, want 512", next.items[0].Downloaded)
	}

	updated, _ = next.Update(itemDoneMsg{label: "config", completedBlobs: 1, totalBlobs: 2})
	next = updated.(model)
	if next.configStatus != "done" {
		t.Fatalf("configStatus after done = %q, want done", next.configStatus)
	}
	if !next.configVerified {
		t.Fatal("configVerified = false, want true")
	}
	if next.completedBlobs != 1 {
		t.Fatalf("completedBlobs after config = %d, want 1", next.completedBlobs)
	}

	updated, _ = next.Update(itemDoneMsg{label: "layer 1/1", completedBlobs: 2, totalBlobs: 2, completedLayer: 1, totalLayers: 1})
	next = updated.(model)
	if next.items[0].Status != "done" {
		t.Fatalf("layer status after done = %q, want done", next.items[0].Status)
	}
	if !next.items[0].Verified {
		t.Fatal("layer verified = false, want true")
	}
	if next.completedLayer != 1 {
		t.Fatalf("completedLayer = %d, want 1", next.completedLayer)
	}

	_, cmd := next.Update(stopMsg{})
	if cmd == nil {
		t.Fatal("stopMsg command = nil, want tea.Quit")
	}
}

func TestRenderCompletedViewShowsFinishedState(t *testing.T) {
	var out bytes.Buffer
	view := RenderCompletedView(&out, Summary{
		Reference:    "library/busybox:1.36",
		Manifest:     "sha256:manifest",
		Platform:     "linux/amd64",
		OutputDir:    "dist/out",
		Concurrency:  2,
		TotalLayers:  1,
		TotalItems:   2,
		UniqueBlobs:  2,
		TotalBlobSum: 1024,
		Items: []Item{
			{Label: "config", Size: 128},
			{Label: "layer 1/1", Size: 896, IsLayer: true},
		},
	}, "dist/archive.tar.gz")

	if !strings.Contains(view, "iget pull complete") {
		t.Fatalf("expected completed title, got: %s", view)
	}
	if !strings.Contains(view, "verification all-passed") {
		t.Fatalf("expected all-passed summary, got: %s", view)
	}
	if !strings.Contains(view, "archive.tar.gz") {
		t.Fatalf("expected archive path in view, got: %s", view)
	}
}

func TestNewTUIReporterReturnsNilForUnsupportedOutputs(t *testing.T) {
	var buffer bytes.Buffer
	if got := NewTUIReporter(&buffer); got != nil {
		t.Fatalf("NewTUIReporter(buffer) = %#v, want nil", got)
	}

	file, err := os.CreateTemp(t.TempDir(), "reporter-out")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	defer func() {
		_ = file.Close()
	}()

	if got := NewTUIReporter(file); got != nil {
		t.Fatalf("NewTUIReporter(file) = %#v, want nil for non-terminal file", got)
	}
}

func TestNewTUIReporterCreatesReporterForTerminal(t *testing.T) {
	originalIsTerminal := isTerminal
	originalGetTermSize := getTermSize
	originalNewTeaRunner := newTeaRunner
	t.Cleanup(func() {
		isTerminal = originalIsTerminal
		getTermSize = originalGetTermSize
		newTeaRunner = originalNewTeaRunner
	})

	file, err := os.CreateTemp(t.TempDir(), "tty")
	if err != nil {
		t.Fatalf("CreateTemp() error = %v", err)
	}
	defer func() {
		_ = file.Close()
	}()

	runCh := make(chan struct{})
	program := &fakeProgram{runCh: runCh}
	isTerminal = func(fd int) bool { return true }
	getTermSize = func(fd int) (int, int, error) { return 120, 40, nil }
	newTeaRunner = func(uiModel model, out *os.File) teaProgramRunner {
		if uiModel.width != 120 {
			t.Fatalf("uiModel.width = %d, want 120", uiModel.width)
		}
		return program
	}

	reporter := NewTUIReporter(file)
	if reporter == nil {
		t.Fatal("NewTUIReporter() = nil, want reporter")
	}
	reporter.Close()

	select {
	case <-runCh:
	default:
		t.Fatal("expected fake tea program Run() to be invoked")
	}
	if len(program.msgs) == 0 {
		t.Fatal("expected reporter close to send stop message")
	}
	if _, ok := program.msgs[len(program.msgs)-1].(stopMsg); !ok {
		t.Fatalf("last msg type = %T, want stopMsg", program.msgs[len(program.msgs)-1])
	}
}

func TestModelInitReturnsNil(t *testing.T) {
	if cmd := newStyledModel(80).Init(); cmd != nil {
		t.Fatalf("Init() = %#v, want nil", cmd)
	}
}

func TestProgressHelperFunctions(t *testing.T) {
	uiModel := newStyledModel(80)

	if got := uiModel.renderProgressBar(0, 0.5, "downloading"); got != "" {
		t.Fatalf("renderProgressBar(0, ...) = %q, want empty", got)
	}
	if got := uiModel.renderProgressBar(8, -1, "pending"); !strings.Contains(got, "░") {
		t.Fatalf("renderProgressBar(negative) = %q, want empty-bar glyphs", got)
	}
	if got := uiModel.renderProgressBar(8, 2, "done"); !strings.Contains(got, "█") {
		t.Fatalf("renderProgressBar(overflow) = %q, want filled glyphs", got)
	}
	if got := gradientColor(0, 1); got != progressGradientStart {
		t.Fatalf("gradientColor(0,1) = %q, want %q", got, progressGradientStart)
	}
	if got := ratio(1, 0, "downloading"); got != 0 {
		t.Fatalf("ratio(total=0) = %f, want 0", got)
	}
	if got := ratio(1, 10, "done"); got != 1 {
		t.Fatalf("ratio(done) = %f, want 1", got)
	}
	if got := formatBytes(1024 * 1024); got != "1.0 MiB" {
		t.Fatalf("formatBytes(1MiB) = %q, want 1.0 MiB", got)
	}
	if got := clamp(1, 2, 4); got != 2 {
		t.Fatalf("clamp(low) = %d, want 2", got)
	}
	if got := clamp(5, 2, 4); got != 4 {
		t.Fatalf("clamp(high) = %d, want 4", got)
	}
	if got := clamp(3, 2, 4); got != 3 {
		t.Fatalf("clamp(mid) = %d, want 3", got)
	}
}
