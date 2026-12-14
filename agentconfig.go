package main

import (
	config "github.com/blindly/spec/internal/config"
)

func structuredClassName(class agentClass) string { return config.StructuredClassName(class) }
