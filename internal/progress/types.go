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
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Reporter consumes progress events during a pull operation.
type Reporter interface {
	Resolved(Summary)
	ItemStarted(Item, int64, int)
	ItemProgress(Item, int64)
	ItemDone(Item, int64, int, int64, int64)
	Close()
}

// Summary describes the overall pull state rendered by the progress UI.
type Summary struct {
	Reference    string
	Manifest     string
	Platform     string
	OutputDir    string
	Concurrency  int
	TotalLayers  int
	TotalItems   int
	UniqueBlobs  int
	TotalBlobSum int64
	Items        []Item
}

// Item describes a single config blob or layer row in the progress UI.
type Item struct {
	Label   string
	Size    int64
	IsLayer bool
}

type reporter struct {
	program teaProgram
	done    chan struct{}
}

type initMsg struct {
	summary Summary
}

type itemStartMsg struct {
	label string
}

type itemProgressMsg struct {
	label      string
	downloaded int64
}

type itemDoneMsg struct {
	label          string
	completedBlobs int64
	totalBlobs     int
	completedLayer int64
	totalLayers    int64
}

type stopMsg struct{}

type itemModel struct {
	Label      string
	Size       int64
	Downloaded int64
	Status     string
	Verified   bool
}

type model struct {
	width           int
	initialized     bool
	reference       string
	manifest        string
	platform        string
	outputDir       string
	concurrency     int
	totalLayers     int
	totalItems      int
	uniqueBlobs     int
	totalBlobBytes  int64
	completedBlobs  int64
	completedLayer  int64
	finished        bool
	configSize      int64
	configBytes     int64
	configStatus    string
	configVerified  bool
	archivePath     string
	archiveVerified bool

	items     []itemModel
	itemIndex map[string]int

	header   lipgloss.Style
	subtle   lipgloss.Style
	success  lipgloss.Style
	pending  lipgloss.Style
	active   lipgloss.Style
	verifyOK lipgloss.Style
	verifyIP lipgloss.Style
}

type tableLayout struct {
	itemWidth     int
	progressWidth int
	detailWidth   int
	downloadWidth int
	verifyWidth   int
}

type tableRowData struct {
	Item     string
	Progress string
	Detail   string
	Download string
	Verify   string
}

type verificationSnapshot struct {
	BlobsVerified  int
	BlobsTotal     int
	LayersVerified int
	LayersTotal    int
	ArchiveOK      bool
	Finished       bool
}

type teaProgram interface {
	Send(tea.Msg)
}
