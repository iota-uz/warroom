package openrouter

import (
	"strings"
	"sync"

	"github.com/iota-uz/warroom/internal/config"
)

var toolUnsupportedModels sync.Map // modelID -> bool

func normalizedMaxTokens(modelID string, requested int, fallback int) int {
	mt := requested
	if mt <= 0 {
		mt = fallback
	}
	cap, err := config.MaxOutputByID(modelID)
	if err == nil && cap > 0 && mt > cap {
		return cap
	}
	return mt
}

func isBadRequest400(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "status code: 400") || strings.Contains(s, "status: 400 bad request")
}

func modelToolsUnsupported(modelID string) bool {
	v, ok := toolUnsupportedModels.Load(modelID)
	if !ok {
		return false
	}
	b, _ := v.(bool)
	return b
}

func markModelToolsUnsupported(modelID string) {
	if strings.TrimSpace(modelID) == "" {
		return
	}
	toolUnsupportedModels.Store(modelID, true)
}
