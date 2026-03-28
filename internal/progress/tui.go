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
	"io"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"golang.org/x/term"
)

type teaProgramRunner interface {
	teaProgram
	Run() (tea.Model, error)
}

var (
	isTerminal   = term.IsTerminal
	getTermSize  = term.GetSize
	newTeaRunner = func(uiModel model, file *os.File) teaProgramRunner {
		return tea.NewProgram(uiModel, tea.WithOutput(file))
	}
)

const (
	maxVisibleLayerRows = 12
	visibleLayerHead    = 6
	visibleLayerTail    = 4
	asciiColumnCount    = 5
)

const (
	progressGradientStart = "#5A56E0"
	progressGradientEnd   = "#EE6FF8"
	progressPercentColor  = "#EE6FF8"
)

// NewTUIReporter creates an interactive terminal reporter when the output is a TTY.
func NewTUIReporter(out io.Writer) Reporter {
	file, ok := out.(*os.File)
	if !ok || !isTerminal(int(file.Fd())) {
		return nil
	}

	uiModel := newStyledModel(detectTerminalWidth(out))

	done := make(chan struct{})
	program := newTeaRunner(uiModel, file)
	go func() {
		_, _ = program.Run()
		close(done)
	}()

	return &reporter{
		program: program,
		done:    done,
	}
}

func newStyledModel(width int) model {
	if width <= 0 {
		width = 100
	}

	return model{
		width:     width,
		itemIndex: make(map[string]int),
		header:    lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12")),
		subtle:    lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		success:   lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true),
		pending:   lipgloss.NewStyle().Foreground(lipgloss.Color("8")),
		active:    lipgloss.NewStyle().Foreground(lipgloss.Color("14")),
		verifyOK:  lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Bold(true),
		verifyIP:  lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Bold(true),
	}
}

func detectTerminalWidth(out io.Writer) int {
	file, ok := out.(*os.File)
	if !ok || !isTerminal(int(file.Fd())) {
		return 100
	}

	width, _, err := getTermSize(int(file.Fd()))
	if err != nil || width <= 0 {
		return 100
	}
	return width
}

func (r *reporter) Resolved(summary Summary) {
	r.program.Send(initMsg{summary: summary})
}

func (r *reporter) ItemStarted(item Item, _ int64, _ int) {
	r.program.Send(itemStartMsg{label: item.Label})
}

func (r *reporter) ItemProgress(item Item, downloaded int64) {
	r.program.Send(itemProgressMsg{
		label:      item.Label,
		downloaded: downloaded,
	})
}

func (r *reporter) ItemDone(item Item, completedBlobs int64, totalBlobs int, completedLayer int64, totalLayers int64) {
	r.program.Send(itemDoneMsg{
		label:          item.Label,
		completedBlobs: completedBlobs,
		totalBlobs:     totalBlobs,
		completedLayer: completedLayer,
		totalLayers:    totalLayers,
	})
}

func (r *reporter) Close() {
	if r == nil {
		return
	}

	r.program.Send(stopMsg{})
	select {
	case <-r.done:
	case <-time.After(3 * time.Second):
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case initMsg:
		m.initialized = true
		m.reference = msg.summary.Reference
		m.manifest = msg.summary.Manifest
		m.platform = msg.summary.Platform
		m.outputDir = msg.summary.OutputDir
		m.concurrency = msg.summary.Concurrency
		m.totalLayers = msg.summary.TotalLayers
		m.totalItems = msg.summary.TotalItems
		m.uniqueBlobs = msg.summary.UniqueBlobs
		m.totalBlobBytes = msg.summary.TotalBlobSum
		m.items = make([]itemModel, 0, len(msg.summary.Items))
		m.itemIndex = make(map[string]int, len(msg.summary.Items))
		m.configStatus = "pending"
		m.configVerified = false
		m.archiveVerified = false
		for _, item := range msg.summary.Items {
			if !item.IsLayer {
				m.configSize = item.Size
				continue
			}

			m.items = append(m.items, itemModel{
				Label:      item.Label,
				Size:       item.Size,
				Downloaded: 0,
				Status:     "pending",
				Verified:   false,
			})
			m.itemIndex[item.Label] = len(m.items) - 1
		}
	case itemStartMsg:
		if msg.label == "config" {
			m.configStatus = "downloading"
			break
		}
		if idx, ok := m.itemIndex[msg.label]; ok {
			m.items[idx].Status = "downloading"
		}
	case itemProgressMsg:
		if msg.label == "config" {
			m.configBytes = msg.downloaded
			if m.configStatus == "pending" {
				m.configStatus = "downloading"
			}
			break
		}
		if idx, ok := m.itemIndex[msg.label]; ok {
			m.items[idx].Downloaded = msg.downloaded
			if m.items[idx].Status == "pending" {
				m.items[idx].Status = "downloading"
			}
		}
	case itemDoneMsg:
		m.completedBlobs = msg.completedBlobs
		m.completedLayer = msg.completedLayer
		if msg.label == "config" {
			m.configBytes = m.configSize
			m.configStatus = "done"
			m.configVerified = true
			break
		}
		if idx, ok := m.itemIndex[msg.label]; ok {
			m.items[idx].Downloaded = m.items[idx].Size
			m.items[idx].Status = "done"
			m.items[idx].Verified = true
		}
	case stopMsg:
		return m, tea.Quit
	}

	return m, nil
}
