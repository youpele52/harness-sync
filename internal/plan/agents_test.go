package plan

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
)

func TestAgentFileIntentsAreDeterministicAndCopyContent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agents")
	first := []byte("first")
	intents, err := AgentFileIntents(root, ".agent.md", []AgentCandidate{{Name: "zeta", Content: []byte("last")}, {Name: "alpha", Content: first}})
	if err != nil || len(intents) != 2 || intents[0].Desired.Destination != filepath.Join(root, "alpha.agent.md") {
		t.Fatalf("intents %+v: %v", intents, err)
	}
	hash := sha256.Sum256(first)
	if intents[0].Desired.Value != fmt.Sprintf("%x", hash) {
		t.Fatal("content digest mismatch")
	}
	first[0] = 'X'
	if string(intents[0].Content) != "first" {
		t.Fatal("candidate content was not copied")
	}
}

func TestAgentFileIntentsRejectUnsafeInputs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "agents")
	for _, agents := range [][]AgentCandidate{{{Name: "../escape", Content: []byte("x")}}, {{Name: "valid"}}, {{Name: "same", Content: []byte("x")}, {Name: "same", Content: []byte("y")}}} {
		if _, err := AgentFileIntents(root, ".md", agents); err == nil {
			t.Fatalf("accepted %+v", agents)
		}
	}
	if _, err := AgentFileIntents(root, ".txt", nil); err == nil {
		t.Fatal("unsupported suffix accepted")
	}
}
