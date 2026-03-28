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
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func (m model) View() string {
	var b strings.Builder

	title := "iget pull progress"
	if m.finished {
		title = "iget pull complete"
	}
	b.WriteString(m.header.Render(title))
	b.WriteString("\n")

	if !m.initialized {
		b.WriteString(m.subtle.Render("resolving image metadata..."))
		return strings.TrimRight(b.String(), "\n")
	}

	if m.reference != "" {
		_, _ = fmt.Fprintf(&b, "%s  platform=%s\n", m.reference, m.platform)
		if m.manifest != "" {
			b.WriteString(m.subtle.Render(fmt.Sprintf("digest=%s", m.manifest)))
			b.WriteString("\n")
		}
		b.WriteString(m.subtle.Render(fmt.Sprintf("output=%s", m.outputDir)))
		b.WriteString("\n")
		b.WriteString(m.subtle.Render(
			fmt.Sprintf("layers=%d  items=%d  unique-blobs=%d  bytes=%s  concurrency=%d",
				m.totalLayers, m.totalItems, m.uniqueBlobs, formatBytes(m.totalBlobBytes), m.concurrency),
		))
		b.WriteString("\n")
	}

	progressLine := fmt.Sprintf("completed blobs %d/%d  layers %d/%d", m.completedBlobs, m.totalItems, m.completedLayer, m.totalLayers)
	if m.finished {
		b.WriteString(m.success.Render(progressLine))
	} else {
		b.WriteString(m.active.Render(progressLine))
	}
	b.WriteString("\n")

	snapshot := m.verificationSnapshot()
	b.WriteString(m.subtle.Render(fmt.Sprintf("verified blobs %d/%d  verified layers %d/%d", snapshot.BlobsVerified, snapshot.BlobsTotal, snapshot.LayersVerified, snapshot.LayersTotal)))
	b.WriteString("\n")

	b.WriteString(m.renderVerificationSummary(snapshot))
	b.WriteString("\n\n")

	layout := computeTableLayout(m.width)
	b.WriteString(layout.renderBorder(m.subtle))
	b.WriteString("\n")
	b.WriteString(layout.renderHeader(m.subtle))
	b.WriteString("\n")
	b.WriteString(layout.renderBorder(m.subtle))
	b.WriteString("\n")
	b.WriteString(layout.renderRow(tableRowData{
		Item:     "config",
		Progress: m.renderProgressCell(layout.progressWidth, ratio(m.configBytes, m.configSize, m.configStatus), m.configStatus),
		Detail:   fmt.Sprintf("%s / %s", formatBytes(m.configBytes), formatBytes(m.configSize)),
		Download: m.renderDownloadStatus(m.configStatus),
		Verify:   m.renderVerifyStatus(m.configVerified),
	}))
	b.WriteString("\n")
	b.WriteString(m.renderArchiveRow(layout))
	b.WriteString("\n")
	b.WriteString(layout.renderBorder(m.subtle))
	b.WriteString("\n\n")

	b.WriteString(layout.renderBorder(m.subtle))
	b.WriteString("\n")
	b.WriteString(layout.renderHeader(m.subtle))
	b.WriteString("\n")
	b.WriteString(layout.renderBorder(m.subtle))
	b.WriteString("\n")

	head, tail, hidden := visibleLayerGroups(m.items)
	for idx, item := range head {
		b.WriteString(m.renderLayerRow(layout, item))
		if idx < len(head)-1 || hidden > 0 || len(tail) > 0 {
			b.WriteString("\n")
		}
	}
	if hidden > 0 {
		b.WriteString(m.subtle.Render(fmt.Sprintf("... %d more layers ...", hidden)))
		if len(tail) > 0 {
			b.WriteString("\n")
		}
	}
	for idx, item := range tail {
		b.WriteString(m.renderLayerRow(layout, item))
		if idx < len(tail)-1 {
			b.WriteString("\n")
		}
	}
	if len(head) > 0 || len(tail) > 0 || hidden > 0 {
		b.WriteString("\n")
	}
	b.WriteString(layout.renderBorder(m.subtle))

	return strings.TrimRight(b.String(), "\n")
}

// RenderCompletedView renders the final non-interactive summary view for a completed pull.
func RenderCompletedView(out io.Writer, summary Summary, archivePath string) string {
	m := newStyledModel(detectTerminalWidth(out))
	m.initialized = true
	m.finished = true
	m.reference = summary.Reference
	m.manifest = summary.Manifest
	m.platform = summary.Platform
	m.outputDir = summary.OutputDir
	m.concurrency = summary.Concurrency
	m.totalLayers = summary.TotalLayers
	m.totalItems = summary.TotalItems
	m.uniqueBlobs = summary.UniqueBlobs
	m.totalBlobBytes = summary.TotalBlobSum
	m.completedBlobs = int64(summary.TotalItems)
	m.completedLayer = int64(summary.TotalLayers)
	m.configStatus = "done"
	m.configVerified = true
	m.archivePath = archivePath
	m.archiveVerified = true

	m.items = make([]itemModel, 0, len(summary.Items))
	for _, item := range summary.Items {
		if !item.IsLayer {
			m.configSize = item.Size
			m.configBytes = item.Size
			continue
		}
		m.items = append(m.items, itemModel{
			Label:      item.Label,
			Size:       item.Size,
			Downloaded: item.Size,
			Status:     "done",
			Verified:   true,
		})
	}

	return m.View()
}

func visibleLayerGroups(items []itemModel) ([]itemModel, []itemModel, int) {
	if len(items) <= maxVisibleLayerRows {
		return items, nil, 0
	}

	head := items[:visibleLayerHead]
	tail := items[len(items)-visibleLayerTail:]
	hidden := len(items) - visibleLayerHead - visibleLayerTail
	return head, tail, hidden
}

func (m model) renderLayerRow(layout tableLayout, item itemModel) string {
	return layout.renderRow(tableRowData{
		Item:     item.Label,
		Progress: m.renderProgressCell(layout.progressWidth, ratio(item.Downloaded, item.Size, item.Status), item.Status),
		Detail:   fmt.Sprintf("%s / %s", formatBytes(item.Downloaded), formatBytes(item.Size)),
		Download: m.renderDownloadStatus(item.Status),
		Verify:   m.renderVerifyStatus(item.Verified),
	})
}

func (m model) renderDownloadStatus(status string) string {
	switch status {
	case "done":
		return m.success.Render("done")
	case "downloading":
		return m.active.Render("downloading")
	default:
		return m.pending.Render("pending")
	}
}

func (m model) renderVerifyStatus(verified bool) string {
	if verified {
		return m.verifyOK.Render("ok")
	}
	return m.verifyIP.Render("pending")
}

func countVerifiedBlobs(configVerified bool, items []itemModel) int {
	total := 0
	if configVerified {
		total++
	}
	for _, item := range items {
		if item.Verified {
			total++
		}
	}
	return total
}

func countVerifiedLayers(items []itemModel) int {
	total := 0
	for _, item := range items {
		if item.Verified {
			total++
		}
	}
	return total
}

func (m model) verificationSnapshot() verificationSnapshot {
	return verificationSnapshot{
		BlobsVerified:  countVerifiedBlobs(m.configVerified, m.items),
		BlobsTotal:     m.totalItems,
		LayersVerified: countVerifiedLayers(m.items),
		LayersTotal:    m.totalLayers,
		ArchiveOK:      m.archiveVerified,
		Finished:       m.finished,
	}
}

func (m model) renderVerificationSummary(snapshot verificationSnapshot) string {
	archiveStatus := "pending"
	if snapshot.ArchiveOK {
		archiveStatus = "ok"
	}
	if snapshot.Finished && snapshot.BlobsVerified == snapshot.BlobsTotal && snapshot.LayersVerified == snapshot.LayersTotal && snapshot.ArchiveOK {
		return m.success.Render(fmt.Sprintf("verification all-passed  blobs=%d/%d  layers=%d/%d  archive=%s", snapshot.BlobsVerified, snapshot.BlobsTotal, snapshot.LayersVerified, snapshot.LayersTotal, archiveStatus))
	}
	return m.active.Render(fmt.Sprintf("verification in-progress  blobs=%d/%d  layers=%d/%d  archive=%s", snapshot.BlobsVerified, snapshot.BlobsTotal, snapshot.LayersVerified, snapshot.LayersTotal, archiveStatus))
}

func (m model) renderArchiveRow(layout tableLayout) string {
	name := "-"
	if m.archivePath != "" {
		name = truncateMiddle(filepath.Base(m.archivePath), layout.detailWidth)
	}
	return layout.renderRow(tableRowData{
		Item:     "archive",
		Progress: "-",
		Detail:   name,
		Download: m.renderDownloadStatus(archiveDownloadState(m.archivePath, m.archiveVerified)),
		Verify:   m.renderVerifyStatus(m.archiveVerified),
	})
}
