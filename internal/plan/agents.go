package plan

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"sort"
)

// AgentCandidate is already-rendered content; native recognition and semantic
// compatibility must be verified separately by the adapter.
type AgentCandidate struct {
	Name    string
	Content []byte
}

type AgentIntent struct {
	Desired DesiredOutput
	Content []byte
}

// AgentFileIntents creates deterministic file candidates without writing or
// authorizing ownership. Suffixes are limited to documented v1 file forms.
func AgentFileIntents(agentRoot, suffix string, agents []AgentCandidate) ([]AgentIntent, error) {
	if !filepath.IsAbs(agentRoot) {
		return nil, fmt.Errorf("agent root must be absolute")
	}
	switch suffix {
	case ".md", ".agent.md", ".toml":
	default:
		return nil, fmt.Errorf("unsupported agent file suffix")
	}
	ordered := append([]AgentCandidate{}, agents...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	result := make([]AgentIntent, 0, len(ordered))
	for i, agent := range ordered {
		if !portableName.MatchString(agent.Name) || len(agent.Content) == 0 || (i > 0 && ordered[i-1].Name == agent.Name) {
			return nil, fmt.Errorf("invalid or duplicate agent candidate")
		}
		digest := sha256.Sum256(agent.Content)
		result = append(result, AgentIntent{Desired: DesiredOutput{Destination: filepath.Join(agentRoot, agent.Name+suffix), Kind: "file", Value: fmt.Sprintf("%x", digest)}, Content: append([]byte{}, agent.Content...)})
	}
	return result, nil
}
