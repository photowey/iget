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
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestTUIInitSeparatesConfigFromLayers(t *testing.T) {
	uiModel := model{
		itemIndex: make(map[string]int),
	}

	updated, _ := uiModel.Update(initMsg{
		summary: Summary{
			Items: []Item{
				{Label: "config", Size: 459, IsLayer: false},
				{Label: "layer 1/1", Size: 2048, IsLayer: true},
			},
		},
	})

	next := updated.(model)
	if next.configSize != 459 {
		t.Fatalf("configSize = %d, want 459", next.configSize)
	}
	if len(next.items) != 1 {
		t.Fatalf("len(items) = %d, want 1", len(next.items))
	}
	if next.items[0].Label != "layer 1/1" {
		t.Fatalf("label = %s, want layer 1/1", next.items[0].Label)
	}
}

func TestViewShowsDigest(t *testing.T) {
	uiModel := model{
		itemIndex: make(map[string]int),
		subtle:    testStyle(),
		header:    testStyle(),
		success:   testStyle(),
		pending:   testStyle(),
		active:    testStyle(),
	}

	updated, _ := uiModel.Update(initMsg{
		summary: Summary{
			Reference:    "library/nginx:1.19",
			Manifest:     "sha256:testdigest",
			Platform:     "linux/amd64",
			OutputDir:    "dist/library_nginx_1_19_linux_amd64",
			Concurrency:  4,
			TotalLayers:  1,
			TotalItems:   2,
			UniqueBlobs:  2,
			TotalBlobSum: 1024,
			Items: []Item{
				{Label: "config", Size: 128, IsLayer: false},
				{Label: "layer 1/1", Size: 896, IsLayer: true},
			},
		},
	})

	view := updated.(model).View()
	if !strings.Contains(view, "digest=sha256:testdigest") {
		t.Fatalf("expected digest in view, got: %s", view)
	}
}

func TestVisibleLayerGroupsCollapsesMiddleRows(t *testing.T) {
	items := make([]itemModel, 0, 14)
	for idx := 1; idx <= 14; idx++ {
		items = append(items, itemModel{
			Label: "layer",
			Size:  int64(idx),
		})
	}

	head, tail, hidden := visibleLayerGroups(items)
	if len(head) != visibleLayerHead {
		t.Fatalf("len(head) = %d, want %d", len(head), visibleLayerHead)
	}
	if len(tail) != visibleLayerTail {
		t.Fatalf("len(tail) = %d, want %d", len(tail), visibleLayerTail)
	}
	if hidden != 4 {
		t.Fatalf("hidden = %d, want 4", hidden)
	}
}

func TestViewShowsVerificationFlagForDoneItems(t *testing.T) {
	uiModel := model{
		initialized:    true,
		itemIndex:      make(map[string]int),
		subtle:         testStyle(),
		header:         testStyle(),
		success:        testStyle(),
		pending:        testStyle(),
		active:         testStyle(),
		totalItems:     2,
		totalLayers:    1,
		configSize:     128,
		configBytes:    128,
		configStatus:   "done",
		configVerified: true,
		items: []itemModel{
			{
				Label:      "layer 1/1",
				Size:       896,
				Downloaded: 896,
				Status:     "done",
				Verified:   true,
			},
		},
	}

	view := uiModel.View()
	if !strings.Contains(view, "ok") {
		t.Fatalf("expected ok status in view, got: %s", view)
	}
	if !strings.Contains(view, "verified blobs 2/2  verified layers 1/1") {
		t.Fatalf("expected verified blob summary in view, got: %s", view)
	}
	if !strings.Contains(view, "verification in-progress") {
		t.Fatalf("expected verification summary in view, got: %s", view)
	}
}

func TestRenderStateShowsPendingVerification(t *testing.T) {
	uiModel := model{
		subtle:  testStyle(),
		success: testStyle(),
		pending: testStyle(),
		active:  testStyle(),
	}
	layout := computeTableLayout(100)
	value := layout.renderRow(tableRowData{
		Item:     "layer 1/1",
		Progress: uiModel.renderProgressCell(layout.progressWidth, 0.5, "downloading"),
		Detail:   "1 MiB / 2 MiB",
		Download: uiModel.renderDownloadStatus("downloading"),
		Verify:   uiModel.renderVerifyStatus(false),
	})
	if !strings.Contains(value, "50%") {
		t.Fatalf("expected inline percent, got: %s", value)
	}
	if !strings.Contains(value, "downloading") {
		t.Fatalf("expected downloading status, got: %s", value)
	}
	if !strings.Contains(value, "pending") {
		t.Fatalf("expected pending verify status, got: %s", value)
	}
}

func TestRenderVerificationSummaryShowsAllPassed(t *testing.T) {
	uiModel := model{
		success:         testStyle(),
		active:          testStyle(),
		verifyOK:        testStyle(),
		verifyIP:        testStyle(),
		totalItems:      7,
		totalLayers:     6,
		archiveVerified: true,
		finished:        true,
		configVerified:  true,
		items: []itemModel{
			{Verified: true},
			{Verified: true},
			{Verified: true},
			{Verified: true},
			{Verified: true},
			{Verified: true},
		},
	}
	value := uiModel.renderVerificationSummary(uiModel.verificationSnapshot())
	if !strings.Contains(value, "verification all-passed") {
		t.Fatalf("expected all-passed summary, got: %s", value)
	}
	if !strings.Contains(value, "archive=ok") {
		t.Fatalf("expected archive ok state, got: %s", value)
	}
}

func TestViewShowsArchiveRow(t *testing.T) {
	uiModel := model{
		initialized:     true,
		itemIndex:       make(map[string]int),
		subtle:          testStyle(),
		header:          testStyle(),
		success:         testStyle(),
		pending:         testStyle(),
		active:          testStyle(),
		verifyOK:        testStyle(),
		verifyIP:        testStyle(),
		totalItems:      1,
		totalLayers:     0,
		archivePath:     "dist/library_busybox_1_36_linux_amd64-image.tar.gz",
		archiveVerified: true,
		configSize:      128,
		configBytes:     128,
		configStatus:    "done",
		configVerified:  true,
	}

	view := uiModel.View()
	if !strings.Contains(view, "archive") {
		t.Fatalf("expected archive row, got: %s", view)
	}
	if !strings.Contains(view, "...") || !strings.Contains(view, "tar.gz") {
		t.Fatalf("expected archive file name, got: %s", view)
	}
}

func TestViewEndsWithBottomBorder(t *testing.T) {
	uiModel := model{
		initialized:    true,
		itemIndex:      make(map[string]int),
		subtle:         testStyle(),
		header:         testStyle(),
		success:        testStyle(),
		pending:        testStyle(),
		active:         testStyle(),
		verifyOK:       testStyle(),
		verifyIP:       testStyle(),
		totalItems:     2,
		totalLayers:    1,
		configSize:     128,
		configBytes:    128,
		configStatus:   "done",
		configVerified: true,
		items: []itemModel{
			{
				Label:      "layer 1/1",
				Size:       896,
				Downloaded: 896,
				Status:     "done",
				Verified:   true,
			},
		},
	}

	view := uiModel.View()
	layout := computeTableLayout(uiModel.width)
	border := layout.renderBorder(testStyle())
	if !strings.HasSuffix(view, border) {
		t.Fatalf("expected view to end with table border, got: %s", view)
	}
	if strings.HasSuffix(view, "\n\n"+border) {
		t.Fatalf("expected no blank line before final border, got: %s", view)
	}
}

func TestTruncateMiddle(t *testing.T) {
	got := truncateMiddle("library_busybox_1_36_linux_amd64-image.tar.gz", 34)
	if len(got) > 34 {
		t.Fatalf("truncateMiddle() length = %d, want <= 34", len(got))
	}
	if !strings.Contains(got, "...") {
		t.Fatalf("truncateMiddle() = %s, want ellipsis", got)
	}
	if !strings.HasPrefix(got, "library_") {
		t.Fatalf("truncateMiddle() = %s, want preserved prefix", got)
	}
	if !strings.HasSuffix(got, "image.tar.gz") {
		t.Fatalf("truncateMiddle() = %s, want preserved suffix", got)
	}
}

func TestTruncateMiddleVerySmallMax(t *testing.T) {
	if got := truncateMiddle("busybox", 3); got != "bus" {
		t.Fatalf("truncateMiddle(3) = %q, want bus", got)
	}
}

func TestComputeTableLayoutExtremes(t *testing.T) {
	wide := computeTableLayout(200)
	if wide.detailWidth != 22 {
		t.Fatalf("wide detailWidth = %d, want 22", wide.detailWidth)
	}
	if wide.progressWidth <= 26 {
		t.Fatalf("wide progressWidth = %d, want > 26", wide.progressWidth)
	}

	tight := computeTableLayout(68)
	if tight.detailWidth != 16 {
		t.Fatalf("tight detailWidth = %d, want 16", tight.detailWidth)
	}
}

func TestViewWhenNotInitializedShowsResolving(t *testing.T) {
	uiModel := model{
		header: testStyle(),
		subtle: testStyle(),
	}

	view := uiModel.View()
	if !strings.Contains(view, "resolving image metadata") {
		t.Fatalf("expected resolving text, got: %s", view)
	}
}

func TestRenderProgressCellKeepsMinimumBarWidth(t *testing.T) {
	uiModel := model{
		subtle:  testStyle(),
		success: testStyle(),
		pending: testStyle(),
		active:  testStyle(),
	}
	value := uiModel.renderProgressCell(7, 0.1, "downloading")
	if !strings.Contains(value, "10%") {
		t.Fatalf("expected percent, got: %s", value)
	}
}

func testStyle() lipgloss.Style {
	return lipgloss.NewStyle()
}
