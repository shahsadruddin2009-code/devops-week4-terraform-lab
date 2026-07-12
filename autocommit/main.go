// Command autocommit watches a git repository for changes and, when any
// are found, automatically stages, commits and pushes them.
//
// It works by polling `git status --porcelain` on an interval rather than
// using filesystem events, so it has no external dependencies and needs
// no elevated permissions.
package main

import (
	"flag"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func currentBranch(dir string) (string, error) {
	out, err := run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func hasChanges(dir string) (bool, string, error) {
	out, err := run(dir, "status", "--porcelain")
	if err != nil {
		return false, "", err
	}
	return strings.TrimSpace(out) != "", out, nil
}

func commitAndPush(dir, branch, publishBranch, messagePrefix string, dryRun bool) error {
	changed, status, err := hasChanges(dir)
	if err != nil {
		return fmt.Errorf("git status failed: %w", err)
	}
	if !changed {
		return nil
	}

	log.Printf("Detected changes:\n%s", status)

	if dryRun {
		log.Printf("[dry-run] would run: git add -A && git commit -m ... && git push origin %s", branch)
		if publishBranch != "" && publishBranch != branch {
			log.Printf("[dry-run] would also merge %s into %s and push origin %s", branch, publishBranch, publishBranch)
		}
		return nil
	}

	if out, err := run(dir, "add", "-A"); err != nil {
		return fmt.Errorf("git add failed: %s: %w", out, err)
	}

	message := fmt.Sprintf("%s %s", messagePrefix, time.Now().Format("2006-01-02 15:04:05"))
	if out, err := run(dir, "commit", "-m", message); err != nil {
		return fmt.Errorf("git commit failed: %s: %w", out, err)
	}
	log.Printf("Committed: %s", message)

	if out, err := run(dir, "push", "origin", branch); err != nil {
		return fmt.Errorf("git push failed: %s: %w", out, err)
	}
	log.Printf("Pushed to origin/%s", branch)

	if publishBranch != "" && publishBranch != branch {
		if err := publishTo(dir, branch, publishBranch); err != nil {
			return fmt.Errorf("publish to %s failed: %w", publishBranch, err)
		}
	}

	return nil
}

// publishTo merges branch into publishBranch and pushes it, so that changes
// made on a working branch (e.g. a feature branch) always land on the
// repository's visible/default branch on GitHub as well. It leaves the repo
// back on the original working branch when done.
func publishTo(dir, branch, publishBranch string) error {
	if out, err := run(dir, "checkout", publishBranch); err != nil {
		return fmt.Errorf("checkout %s failed: %s: %w", publishBranch, out, err)
	}
	if out, err := run(dir, "pull", "origin", publishBranch); err != nil {
		return fmt.Errorf("pull origin/%s failed: %s: %w", publishBranch, out, err)
	}
	if out, err := run(dir, "merge", "--no-ff", "-m", fmt.Sprintf("auto-merge: %s into %s", branch, publishBranch), branch); err != nil {
		run(dir, "checkout", branch) // best effort: return to working branch
		return fmt.Errorf("merge %s into %s failed: %s: %w", branch, publishBranch, out, err)
	}
	if out, err := run(dir, "push", "origin", publishBranch); err != nil {
		run(dir, "checkout", branch) // best effort: return to working branch
		return fmt.Errorf("push origin/%s failed: %s: %w", publishBranch, out, err)
	}
	log.Printf("Merged %s into %s and pushed origin/%s", branch, publishBranch, publishBranch)

	if out, err := run(dir, "checkout", branch); err != nil {
		return fmt.Errorf("checkout back to %s failed: %s: %w", branch, out, err)
	}
	return nil
}

func main() {
	repo := flag.String("repo", ".", "path to the git repository to watch")
	interval := flag.Duration("interval", 10*time.Second, "how often to check for changes")
	branch := flag.String("branch", "", "branch to push to (defaults to current branch)")
	publishBranch := flag.String("publish-branch", "master", "branch to merge and push changes into after committing, so they always land on the repo's default/visible branch on GitHub (set to \"\" to disable)")
	message := flag.String("message", "auto-commit:", "commit message prefix (timestamp is appended)")
	dryRun := flag.Bool("dry-run", false, "log what would happen without actually committing/pushing")
	once := flag.Bool("once", false, "check once and exit instead of looping")
	flag.Parse()

	targetBranch := *branch
	if targetBranch == "" {
		b, err := currentBranch(*repo)
		if err != nil {
			log.Fatalf("failed to detect current branch: %v", err)
		}
		targetBranch = b
	}

	log.Printf("Watching %s (branch=%s, publish-branch=%s, interval=%s, dry-run=%v)", *repo, targetBranch, *publishBranch, *interval, *dryRun)

	check := func() {
		if err := commitAndPush(*repo, targetBranch, *publishBranch, *message, *dryRun); err != nil {
			log.Printf("error: %v", err)
		}
	}

	check()
	if *once {
		return
	}

	ticker := time.NewTicker(*interval)
	defer ticker.Stop()
	for range ticker.C {
		check()
	}
}
