package main

import (
	config "github.com/blindly/spec/internal/config"
)

// The configuration model lives in internal/config. Root keeps thin aliases
// and wrappers so command code reads naturally and call sites stay stable.

type Config = config.Config
type configIssue = config.ConfigIssue
type configKey = config.ConfigKey
type agentClass = config.AgentClass
type agentConfigFile = config.AgentConfigFile
type agentSetting = config.AgentSetting
type agentSettings = config.AgentSettings
type verifyCheck = config.VerifyCheck

const (
	baseAgent           = config.BaseAgent
	designAgent         = config.DesignAgent
	implementationAgent = config.ImplementationAgent
	reviewAgent         = config.ReviewAgent
	defaultAgentTimeout = config.DefaultAgentTimeout
)

var (
	configKeys             = config.ConfigKeys
	structuredAgentAliases = config.StructuredAgentAliases
	globalConfigTemplate   = config.GlobalConfigTemplate
	repoConfigTemplate     = config.RepoConfigTemplate
)

func defaultConfig() Config { return config.DefaultConfig() }

func loadConfig(root string) Config { return config.LoadConfig(root) }

func globalConfigPath() string { return config.GlobalConfigPath() }

func parseConfigFile(path string) map[string]string { return config.ParseConfigFile(path) }

func repoConfigPath(root string) string { return config.RepoConfigPath(root) }

func configFileSkills(path string) []string { return config.ConfigFileSkills(path) }

func unionStrings(a, b []string) []string { return config.UnionStrings(a, b) }

func setConfigKey(root, key, value string) error { return config.SetConfigKey(root, key, value) }

func setConfigKeyIn(path, key, value string) error { return config.SetConfigKeyIn(path, key, value) }

func setStructuredAgentConfigValue(path, key, value string) error {
	return config.SetStructuredAgentConfigValue(path, key, value)
}

func initGlobalConfig(force bool) (string, error) { return config.InitGlobalConfig(force) }

func initRepoConfig(root string, force bool) (string, error) {
	return config.InitRepoConfig(root, force)
}

// Config methods are defined on config.Config and reached through the alias.

func unquote(v string) string { return config.Unquote(v) }

func parseList(v string) []string { return config.ParseList(v) }
