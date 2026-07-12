// Command dashboard serves a small HTML page showing the git commit/push
// log (hash, author, date, message) for a repository.
package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"os/exec"
	"strings"
)

// Commit represents a single entry in the git log.
type Commit struct {
	Hash    string
	Short   string
	Author  string
	Email   string
	Date    string
	Message string
}

const unitSep = "\x1f" // ASCII unit separator, unlikely to appear in commit data
const recordSep = "\x1e"

var pageTemplate = template.Must(template.New("dashboard").Parse(`
<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Git Log Dashboard</title>
  <meta http-equiv="refresh" content="15">
  <style>
    body { font-family: Arial, sans-serif; margin: 2rem; background: #f5f5f5; color: #222; }
    h1 { margin-bottom: 0.25rem; }
    .subtitle { color: #666; margin-bottom: 1.5rem; }
    table { width: 100%; border-collapse: collapse; background: #fff; box-shadow: 0 1px 3px rgba(0,0,0,0.1); }
    th, td { text-align: left; padding: 0.6rem 0.8rem; border-bottom: 1px solid #eee; }
    th { background: #2d3748; color: #fff; position: sticky; top: 0; }
    tr:hover { background: #f0f4ff; }
    code { background: #eee; padding: 2px 5px; border-radius: 3px; }
    .empty { padding: 2rem; text-align: center; color: #888; }
  </style>
</head>
<body>
  <h1>Git Log Dashboard</h1>
  <div class="subtitle">Repository: <code>{{.Repo}}</code> &mdash; {{len .Commits}} commit(s) &mdash; auto-refreshes every 15s</div>
  {{if .Commits}}
  <table>
    <thead>
      <tr><th>Hash</th><th>Author</th><th>Email</th><th>Date</th><th>Message</th></tr>
    </thead>
    <tbody>
      {{range .Commits}}
      <tr>
        <td><code>{{.Short}}</code></td>
        <td>{{.Author}}</td>
        <td>{{.Email}}</td>
        <td>{{.Date}}</td>
        <td>{{.Message}}</td>
      </tr>
      {{end}}
    </tbody>
  </table>
  {{else}}
  <div class="empty">No commits found. Is this a git repository with at least one commit?</div>
  {{end}}
</body>
</html>
`))

type pageData struct {
	Repo    string
	Commits []Commit
}

func getCommits(repoPath string) ([]Commit, error) {
	format := strings.Join([]string{"%H", "%h", "%an", "%ae", "%ad"}, unitSep) + unitSep + "%s"
	cmd := exec.Command("git", "-C", repoPath, "log",
		"--date=format:%Y-%m-%d %H:%M:%S",
		"--max-count=100",
		"--pretty=format:"+format+recordSep)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var commits []Commit
	records := strings.Split(string(out), recordSep)
	for _, rec := range records {
		rec = strings.TrimSpace(strings.TrimPrefix(rec, "\n"))
		if rec == "" {
			continue
		}
		fields := strings.Split(rec, unitSep)
		if len(fields) < 6 {
			continue
		}
		commits = append(commits, Commit{
			Hash:    fields[0],
			Short:   fields[1],
			Author:  fields[2],
			Email:   fields[3],
			Date:    fields[4],
			Message: fields[5],
		})
	}
	return commits, nil
}

func main() {
	repo := flag.String("repo", ".", "path to the git repository to display the log for")
	addr := flag.String("addr", ":8080", "address to listen on")
	flag.Parse()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		commits, err := getCommits(*repo)
		if err != nil {
			http.Error(w, "failed to read git log: "+err.Error(), http.StatusInternalServerError)
			return
		}
		data := pageData{Repo: *repo, Commits: commits}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := pageTemplate.Execute(w, data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	log.Printf("Git log dashboard listening on %s (repo=%s)", *addr, *repo)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
