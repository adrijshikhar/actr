package main

import (
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/spf13/cobra"
)

func applyPublicDefaults(cmd *cobra.Command, cfgDir string, publicURL *string, allowHTTP *bool) error {
	yamlCfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return err
	}
	if publicURL != nil && !cmd.Flags().Changed("public-url") && strings.TrimSpace(yamlCfg.PublicURL) != "" {
		*publicURL = strings.TrimSpace(yamlCfg.PublicURL)
	}
	if allowHTTP != nil && !cmd.Flags().Changed("allow-http") && yamlCfg.AllowHTTP {
		*allowHTTP = true
	}
	return nil
}
