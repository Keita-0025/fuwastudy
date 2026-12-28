package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

type phrasesOutput struct {
	Version int                      `json:"version"`
	Count   int                      `json:"count"`
	Phrases []curriculum.AudioPhrase `json:"phrases"`
}

func main() {
	contentDir := flag.String("content-dir", "../../content", "path to content directory")
	outPath := flag.String("out", "", "optional output JSON file path (stdout when empty)")
	flag.Parse()

	repo, err := curriculum.LoadFromDir(*contentDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load content: %v\n", err)
		os.Exit(1)
	}

	phrases := curriculum.ExtractAudioPhrases(repo)
	payload := phrasesOutput{
		Version: 1,
		Count:   len(phrases),
		Phrases: phrases,
	}

	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to encode phrases JSON: %v\n", err)
		os.Exit(1)
	}
	raw = append(raw, '\n')

	if *outPath == "" {
		if _, err := os.Stdout.Write(raw); err != nil {
			fmt.Fprintf(os.Stderr, "failed to write stdout: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := os.WriteFile(*outPath, raw, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "failed to write %s: %v\n", *outPath, err)
		os.Exit(1)
	}
}
