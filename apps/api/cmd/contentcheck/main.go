package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

func main() {
	dir := flag.String("content-dir", "../../content", "path to content directory")
	flag.Parse()

	repo, err := curriculum.LoadFromDir(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load content: %v\n", err)
		os.Exit(1)
	}
	errs := curriculum.Validate(repo)
	if len(errs) > 0 {
		fmt.Fprintf(os.Stderr, "content integrity check failed (%d errors):\n", len(errs))
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "  - %s\n", e)
		}
		os.Exit(1)
	}
	fmt.Printf(
		"content integrity check passed: subjects=%d units=%d skills=%d questions=%d letters=%d gacha=%d\n",
		len(repo.Subjects()),
		len(repo.Units()),
		len(repo.Skills()),
		len(repo.Questions()),
		len(repo.Letters()),
		len(repo.GachaItems()),
	)
}
