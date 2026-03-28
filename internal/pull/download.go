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

package pull

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"github.com/photowey/iget/internal/hub"
	"github.com/photowey/iget/internal/oci"
	"github.com/photowey/iget/internal/progress"
)

func downloadBlobs(ctx context.Context, client *hub.Client, plan downloadPlan) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan downloadItem)
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
		started  atomic.Int64
		done     atomic.Int64
		layers   atomic.Int64
	)
	total := len(plan.Items)
	totalLayers := countLayerItems(plan.Items)

	setErr := func(err error) {
		if err == nil {
			return
		}
		once.Do(func() {
			firstErr = err
			cancel()
		})
	}

	for workerID := 1; workerID <= plan.Concurrency; workerID++ {
		id := workerID
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				select {
				case <-ctx.Done():
					return
				default:
				}

				current := started.Add(1)
				progressItem := toProgressItem(item)
				if plan.Reporter != nil {
					plan.Reporter.ItemStarted(progressItem, current, total)
				} else {
					logf(plan.Out, "[%d/%d] start %s digest=%s size=%s",
						current,
						total,
						item.Label,
						shortDigest(item.Descriptor.Digest),
						formatBytes(item.Descriptor.Size),
					)
				}

				dest, err := oci.BlobPath(plan.Root, item.Descriptor.Digest)
				if err != nil {
					setErr(err)
					return
				}

				if err := client.FetchBlob(ctx, plan.Repository, item.Descriptor, dest, func(downloaded int64) {
					if plan.Reporter != nil {
						plan.Reporter.ItemProgress(progressItem, downloaded)
					}
				}); err != nil {
					setErr(err)
					return
				}

				completed := done.Add(1)
				if item.IsLayer {
					layerCompleted := layers.Add(1)
					if plan.Reporter != nil {
						plan.Reporter.ItemDone(progressItem, completed, total, layerCompleted, totalLayers)
					} else {
						logf(plan.Out, "[%d/%d] done %s worker=%d layers=%d/%d digest=%s size=%s",
							completed, total, item.Label, id, layerCompleted, totalLayers,
							shortDigest(item.Descriptor.Digest),
							formatBytes(item.Descriptor.Size),
						)
					}
					continue
				}

				if plan.Reporter != nil {
					plan.Reporter.ItemDone(progressItem, completed, total, layers.Load(), totalLayers)
				} else {
					logf(plan.Out, "[%d/%d] done %s worker=%d digest=%s size=%s",
						completed, total, item.Label, id,
						shortDigest(item.Descriptor.Digest),
						formatBytes(item.Descriptor.Size),
					)
				}
			}
		}()
	}

enqueue:
	for _, item := range plan.Items {
		select {
		case <-ctx.Done():
			break enqueue
		case jobs <- item:
		}
	}
	close(jobs)
	wg.Wait()

	if firstErr != nil {
		return firstErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if plan.Reporter == nil {
		logf(plan.Out, "Download complete: blobs=%d/%d, layers=%d/%d", done.Load(), total, layers.Load(), totalLayers)
	}

	return nil
}

func buildDownloadItems(config hub.Descriptor, layers []hub.Descriptor) []downloadItem {
	items := make([]downloadItem, 0, len(layers)+1)
	items = append(items, downloadItem{
		Descriptor: config,
		Label:      "config",
		IsLayer:    false,
	})

	for idx, layer := range layers {
		items = append(items, downloadItem{
			Descriptor: layer,
			Label:      fmt.Sprintf("layer %d/%d", idx+1, len(layers)),
			IsLayer:    true,
		})
	}

	return items
}

func dedupeDownloadItems(items []downloadItem) []downloadItem {
	seen := make(map[string]struct{}, len(items))
	out := make([]downloadItem, 0, len(items))
	for _, item := range items {
		key := item.Descriptor.Digest
		if key == "" {
			key = item.Label
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, item)
	}
	totalLayers := countLayerItems(out)
	layerIndex := int64(1)
	for idx := range out {
		if !out[idx].IsLayer {
			continue
		}
		out[idx].Label = fmt.Sprintf("layer %d/%d", layerIndex, totalLayers)
		layerIndex++
	}
	return out
}

func countLayerItems(items []downloadItem) int64 {
	total := int64(0)
	for _, item := range items {
		if item.IsLayer {
			total++
		}
	}
	return total
}

func toProgressItems(items []downloadItem) []progress.Item {
	out := make([]progress.Item, 0, len(items))
	for _, item := range items {
		out = append(out, toProgressItem(item))
	}
	return out
}

func toProgressItem(item downloadItem) progress.Item {
	return progress.Item{
		Label:   item.Label,
		Size:    item.Descriptor.Size,
		IsLayer: item.IsLayer,
	}
}
