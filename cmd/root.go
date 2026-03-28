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
	"os"
	"time"

	igetconfig "github.com/photowey/iget/internal/config"
	"github.com/photowey/iget/internal/defaults"
	pullpkg "github.com/photowey/iget/internal/pull"
	igetversion "github.com/photowey/iget/internal/version"
	"github.com/spf13/cobra"
)

// Execute runs the root command against the process IO streams.
func Execute() error {
	return newRootCommand(pullpkg.Pull, igetconfig.NewStore(), ioStreams{
		In:  os.Stdin,
		Out: os.Stdout,
		Err: os.Stderr,
	}).Execute()
}

func newRootCommand(runPull pullFunc, store *igetconfig.Store, streams ioStreams) *cobra.Command {
	flags := pullFlags{
		platform:    "linux/amd64",
		concurrency: defaults.PullConcurrency(),
		timeout:     15 * time.Minute,
	}

	rootCmd := &cobra.Command{
		Use:           "iget [flags] <image>",
		Short:         "Download Docker Hub images into a local OCI layout and Docker archive",
		Long:          "iget downloads image metadata and blobs from Docker Hub, stores them as an OCI image layout, exports a Docker-compatible tar.gz archive, and verifies digests against the remote registry.",
		Args:          cobra.MaximumNArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		Version:       igetversion.Now(),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return cmd.Help()
			}
			return executePull(cmd, args[0], flags, runPull, store)
		},
	}

	rootCmd.SetIn(streams.In)
	rootCmd.SetOut(streams.Out)
	rootCmd.SetErr(streams.Err)
	rootCmd.SetVersionTemplate("{{printf \"%s\\n\" .Version}}")

	bindPullFlags(rootCmd.Flags(), &flags)
	rootCmd.AddCommand(newPullCommand(&flags, runPull, store))
	rootCmd.AddCommand(newConfigCommand(store))

	return rootCmd
}
