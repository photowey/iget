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
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/lucasb-eyer/go-colorful"
)

func archiveDownloadState(archivePath string, verified bool) string {
	if verified {
		return "done"
	}
	if archivePath != "" {
		return "downloading"
	}
	return "pending"
}

func truncateMiddle(value string, max int) string {
	if max <= 0 || len(value) <= max {
		return value
	}
	if max <= 3 {
		return value[:max]
	}

	head := (max - 3) / 2
	tail := max - 3 - head
	return value[:head] + "..." + value[len(value)-tail:]
}

func computeTableLayout(width int) tableLayout {
	if width <= 0 {
		width = 100
	}

	usableWidth := clamp(width-2, 68, 118)
	itemWidth := 12
	downloadWidth := 11
	verifyWidth := 7
	available := usableWidth - itemWidth - downloadWidth - verifyWidth - asciiTableOverhead()
	if available < 32 {
		available = 32
	}

	progressWidth := clamp(int(float64(available)*0.65), 26, 46)
	detailWidth := available - progressWidth
	if detailWidth > 22 {
		progressWidth += detailWidth - 22
		detailWidth = 22
	}
	if detailWidth < 16 {
		detailWidth = 16
		progressWidth = available - detailWidth
	}

	return tableLayout{
		itemWidth:     itemWidth,
		progressWidth: progressWidth,
		detailWidth:   detailWidth,
		downloadWidth: downloadWidth,
		verifyWidth:   verifyWidth,
	}
}

func (layout tableLayout) renderHeader(subtle lipgloss.Style) string {
	return subtle.Render(layout.joinColumns(tableRowData{
		Item:     "item",
		Progress: "progress",
		Detail:   "detail",
		Download: "download",
		Verify:   "verify",
	}))
}

func (layout tableLayout) renderBorder(subtle lipgloss.Style) string {
	segments := []int{
		layout.itemWidth,
		layout.progressWidth,
		layout.detailWidth,
		layout.downloadWidth,
		layout.verifyWidth,
	}
	var b strings.Builder
	b.WriteString("+")
	for _, width := range segments {
		b.WriteString(strings.Repeat("-", width+2))
		b.WriteString("+")
	}
	return subtle.Render(b.String())
}

func (layout tableLayout) renderRow(row tableRowData) string {
	return layout.joinColumns(tableRowData{
		Item:     truncateMiddle(row.Item, layout.itemWidth),
		Progress: row.Progress,
		Detail:   truncateMiddle(row.Detail, layout.detailWidth),
		Download: row.Download,
		Verify:   row.Verify,
	})
}

func (layout tableLayout) joinColumns(row tableRowData) string {
	cells := []string{
		renderCell(layout.itemWidth, row.Item),
		renderCell(layout.progressWidth, row.Progress),
		renderCell(layout.detailWidth, row.Detail),
		renderCell(layout.downloadWidth, row.Download),
		renderCell(layout.verifyWidth, row.Verify),
	}
	return "| " + strings.Join(cells, " | ") + " |"
}

func (m model) renderProgressCell(width int, value float64, status string) string {
	percentText := fmt.Sprintf("%3.0f%%", value*100)
	barWidth := width - lipgloss.Width(percentText) - 1
	if barWidth < 6 {
		barWidth = 6
	}
	bar := m.renderProgressBar(barWidth, value, status)
	percentStyle := m.active
	if status == "done" {
		percentStyle = m.success
	}
	return lipgloss.NewStyle().Width(width).Render(bar + " " + percentStyle.Render(percentText))
}

func renderCell(width int, value string) string {
	return lipgloss.NewStyle().
		Width(width).
		MaxWidth(width).
		Render(value)
}

func (m model) renderProgressBar(width int, value float64, status string) string {
	if width <= 0 {
		return ""
	}
	if value < 0 {
		value = 0
	}
	if value > 1 {
		value = 1
	}

	filled := int(float64(width) * value)
	if value > 0 && filled == 0 {
		filled = 1
	}
	if filled > width {
		filled = width
	}

	emptyStyle := m.subtle
	if status != "done" {
		emptyStyle = m.pending
	}

	var b strings.Builder
	for idx := 0; idx < filled; idx++ {
		color := gradientColor(idx, filled)
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(color)).Render("█"))
	}
	b.WriteString(emptyStyle.Render(strings.Repeat("░", width-filled)))
	return b.String()
}

func gradientColor(idx int, total int) string {
	if total <= 1 {
		return progressGradientStart
	}

	start, err := colorful.Hex(progressGradientStart)
	if err != nil {
		return progressGradientStart
	}
	end, err := colorful.Hex(progressGradientEnd)
	if err != nil {
		return progressGradientEnd
	}
	return start.BlendLuv(end, float64(idx)/float64(total-1)).Hex()
}

func ratio(downloaded int64, total int64, status string) float64 {
	if status == "done" {
		return 1
	}
	if total <= 0 {
		return 0
	}
	return float64(downloaded) / float64(total)
}

func formatBytes(size int64) string {
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	div, exp := int64(unit), 0
	for n := size / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(size)/float64(div), "KMGTPE"[exp])
}

func clamp(value int, min int, max int) int {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func asciiTableOverhead() int {
	return asciiColumnCount*3 + 1
}
