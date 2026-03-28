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

package cmd

import (
	"context"
	"fmt"
	"io"
	"time"

	igetconfig "github.com/photowey/iget/internal/config"
	pullpkg "github.com/photowey/iget/internal/pull"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func newPullCommand(flags *pullFlags, runPull pullFunc, store *igetconfig.Store) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "pull <image>",
		Short:         "Pull an image from Docker Hub and export a Docker archive",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return executePull(cmd, args[0], *flags, runPull, store)
		},
	}

	bindPullFlags(cmd.Flags(), flags)
	return cmd
}

func bindPullFlags(flagSet *pflag.FlagSet, flags *pullFlags) {
	flagSet.StringVar(&flags.output, "output", "", "directory for the OCI image layout")
	flagSet.StringVar(&flags.platform, "platform", flags.platform, "target platform in os/arch[/variant] format")
	flagSet.IntVar(&flags.concurrency, "concurrency", flags.concurrency, "maximum number of concurrent blob downloads")
	flagSet.DurationVar(&flags.timeout, "timeout", flags.timeout, "overall pull timeout; 0 disables timeout")
}

func executePull(cmd *cobra.Command, source string, flags pullFlags, runPull pullFunc, store *igetconfig.Store) error {
	resolvedFlags, err := resolvePullFlags(cmd, flags, store)
	if err != nil {
		return err
	}

	summary, err := executePullRun(cmd, source, resolvedFlags, runPull)
	if err != nil {
		return err
	}

	writePullSummary(cmd.OutOrStdout(), summary)
	return nil
}

func executePullRun(cmd *cobra.Command, source string, flags pullFlags, runPull pullFunc) (pullpkg.Summary, error) {
	ctx, cancel := context.WithCancel(cmd.Context())
	if flags.timeout > 0 {
		ctx, cancel = context.WithTimeout(cmd.Context(), flags.timeout)
	}
	defer cancel()

	return runPull(ctx, pullpkg.Options{
		Source:      source,
		OutputDir:   flags.output,
		Platform:    flags.platform,
		Proxy:       flags.proxy,
		Concurrency: flags.concurrency,
		Timeout:     flags.timeout,
		Stdout:      cmd.OutOrStdout(),
		Stderr:      cmd.ErrOrStderr(),
	})
}

func writePullSummary(out io.Writer, summary pullpkg.Summary) {
	_, _ = fmt.Fprintf(out, "Saved OCI layout to: %s\n", summary.OutputDir)
	_, _ = fmt.Fprintf(out, "Docker archive:  %s\n", summary.ArchivePath)
	_, _ = fmt.Fprintf(out, "Archive digest:  %s\n", summary.ArchiveDigest)
	_, _ = fmt.Fprintf(out, "Manifest digest: %s\n", summary.ManifestDigest)
	_, _ = fmt.Fprintf(out, "Config digest:   %s\n", summary.ConfigDigest)
	_, _ = fmt.Fprintf(out, "Layer count:     %d\n", summary.LayerCount)
	_, _ = fmt.Fprintf(out, "Blob size:       %s (%d bytes)\n", humanBytes(summary.TotalBlobSize), summary.TotalBlobSize)
	_, _ = fmt.Fprintf(out, "Verify:          %s\n", renderVerificationLine(summary))
}

func renderVerificationLine(summary pullpkg.Summary) string {
	manifest := "[wait]"
	if summary.ManifestVerified {
		manifest = "[ok]"
	}
	config := "[wait]"
	if summary.ConfigVerified {
		config = "[ok]"
	}
	layers := fmt.Sprintf("[wait | 0/%d]", summary.LayerCount)
	if summary.LayersVerified {
		layers = fmt.Sprintf("[ok | %d/%d]", summary.LayerCount, summary.LayerCount)
	}
	archive := "[wait]"
	if summary.ArchiveVerified {
		archive = "[ok]"
	}
	return fmt.Sprintf("manifest=%s  config=%s  layers=%s  archive=%s", manifest, config, layers, archive)
}

func humanBytes(size int64) string {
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

func resolvePullFlags(cmd *cobra.Command, flags pullFlags, store *igetconfig.Store) (pullFlags, error) {
	cfg, err := store.Load()
	if err != nil {
		return pullFlags{}, err
	}

	resolved := flags
	if !cmd.Flags().Changed("output") {
		resolved.output = cfg.Pull.Output
	}
	if !cmd.Flags().Changed("platform") {
		resolved.platform = cfg.Pull.Platform
	}
	resolved.proxy = cfg.Network.Proxy
	if !cmd.Flags().Changed("concurrency") {
		resolved.concurrency = cfg.Pull.Concurrency
	}
	if !cmd.Flags().Changed("timeout") {
		timeout, err := time.ParseDuration(cfg.Pull.Timeout)
		if err != nil {
			return pullFlags{}, fmt.Errorf("parse timeout from config: %w", err)
		}
		resolved.timeout = timeout
	}
	if resolved.timeout < 0 {
		return pullFlags{}, fmt.Errorf("timeout must be greater than or equal to 0")
	}

	return resolved, nil
}
