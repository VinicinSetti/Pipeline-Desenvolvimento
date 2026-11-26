package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/viniciussetti/multi-agent-pipeline/internal/config"
)

func TestInitHelpAndPreservation(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pipeline.yaml")
	var output bytes.Buffer
	if err := Run(ctx, []string{"--help"}, &output, &output); err != nil || output.Len() == 0 {
		t.Fatal(err)
	}
	if err := Run(ctx, []string{"init", "--config", path}, &output, &output); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	token, err := os.Stat(c.API.TokenFile)
	if err != nil || token.Mode().Perm() != 0600 {
		t.Fatal(token, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = Run(ctx, []string{"init", "--config", path}, &output, &output); err == nil {
		t.Fatal("overwrote configuration")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("configuration changed")
	}
}
