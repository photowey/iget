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
	"encoding/json"
	"errors"
	"fmt"
	"os"

	igetconfig "github.com/photowey/iget/internal/config"
	"github.com/spf13/cobra"
)

var (
	configMarshalIndent = json.MarshalIndent
	configStat          = os.Stat
)

func newConfigCommand(store *igetconfig.Store) *cobra.Command {
	configCmd := &cobra.Command{
		Use:           "config",
		Short:         "Show or update iget configuration",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := store.Load()
			if err != nil {
				return err
			}
			path, err := store.Path()
			if err != nil {
				return err
			}

			payload, err := configMarshalIndent(cfg, "", "  ")
			if err != nil {
				return fmt.Errorf("marshal config output: %w", err)
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Config file: %s\n\n", path)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\n", payload)
			return nil
		},
	}

	configCmd.AddCommand(newConfigSetCommand(store))
	return configCmd
}

func newConfigSetCommand(store *igetconfig.Store) *cobra.Command {
	return &cobra.Command{
		Use:           "set <key=value>",
		Short:         "Set a configuration value",
		Example:       "iget config set pull.platform=linux/arm64\niget config set pull.concurrency=8",
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, path, err := ensureConfig(store)
			if err != nil {
				return err
			}
			if err := igetconfig.ApplyAssignment(&cfg, args[0]); err != nil {
				return err
			}
			if err := store.Save(cfg); err != nil {
				return err
			}

			payload, err := configMarshalIndent(cfg, "", "  ")
			if err != nil {
				return fmt.Errorf("marshal config output: %w", err)
			}

			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Updated %s\n\n", path)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "%s\n", payload)
			return nil
		},
	}
}

func ensureConfig(store *igetconfig.Store) (igetconfig.Config, string, error) {
	cfg, err := store.Load()
	if err != nil {
		return igetconfig.Config{}, "", err
	}

	path, err := store.Path()
	if err != nil {
		return igetconfig.Config{}, "", err
	}

	if _, err := configStat(path); errors.Is(err, os.ErrNotExist) {
		if err := store.Save(cfg); err != nil {
			return igetconfig.Config{}, "", err
		}
	} else if err != nil {
		return igetconfig.Config{}, "", fmt.Errorf("stat config file %s: %w", path, err)
	}

	return cfg, path, nil
}
