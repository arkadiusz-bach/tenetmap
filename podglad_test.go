package tenetmap

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The preview never reads api.github.com (TEN-153): every copy of the app reading GitHub takes requests from the one
// address's hourly limit, and the app on 8765 then stops refreshing pull requests. Each container of tenetmap-server
// that scripts/podglad.sh starts gets TENETMAP_GITHUB=off, or TENETMAP_GITHUB_API (a stand-in) when that is set.
func TestPreviewDoesNotReadGitHub(t *testing.T) {
	data, err := os.ReadFile("scripts/podglad.sh")
	if err != nil {
		t.Fatal(err)
	}
	script := strings.ReplaceAll(string(data), "\\\n", " ")
	var runs []string
	for _, line := range strings.Split(script, "\n") {
		if strings.Contains(line, "docker run") && strings.Contains(line, "tenetmap-server") {
			runs = append(runs, line)
		}
	}
	if len(runs) == 0 {
		t.Fatal("scripts/podglad.sh starts no container of tenetmap-server")
	}
	for _, run := range runs {
		if !strings.Contains(run, `-e "$GITHUB"`) {
			t.Errorf("the preview starts without the GitHub setting: %s", strings.TrimSpace(run))
		}
	}
	choice := regexp.MustCompile(`(?s)if \[ -n "\$\{TENETMAP_GITHUB_API:-\}" \]; then\s+GITHUB="TENETMAP_GITHUB_API=\$TENETMAP_GITHUB_API"\s+else\s+GITHUB=TENETMAP_GITHUB=off\s+fi`)
	if !choice.MatchString(script) {
		t.Error("scripts/podglad.sh does not set GITHUB to TENETMAP_GITHUB=off, or to the stand-in TENETMAP_GITHUB_API")
	}
}
