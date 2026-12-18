package buildinfo

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// StampPattern parses "<major>.<yy>.<mm>-build-<ddhhmm>", tolerating a
// leading v and missing minor/build parts.
var StampPattern = regexp.MustCompile(`^v?(\d+)(?:\.(\d+)\.(\d+)(?:[-_]build-(\d+))?)?`)

// StampVersion rewrites <root>/VERSION as <major>.<yy>.<mm>-build-<ddhhmm>
// and returns the stamp. An absent file means the repo hasn't opted into
// versioned releases — it returns "" and writes nothing. major > 0 forces
// the major; otherwise the file's own major is kept (so bumping it is just
// editing VERSION) and only auto-increments when the fresh stamp would
// sort before the stored one — a clock regression.
func StampVersion(root string, major int) (string, error) {
	path := filepath.Join(root, "VERSION")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if major == 0 {
		major = 1
	}
	prevYY, prevMM, prevStamp := -1, -1, -1
	if m := StampPattern.FindStringSubmatch(strings.TrimSpace(string(data))); m != nil {
		if forced := Atoi(m[1]); major == 1 && forced > 0 {
			major = forced
		}
		if m[2] != "" {
			prevYY, prevMM, prevStamp = Atoi(m[2]), Atoi(m[3]), Atoi(m[4])
		}
	}
	now := time.Now()
	yy, mm := now.Year()%100, int(now.Month())
	ds := fmt.Sprintf("%02d%02d%02d", now.Day(), now.Hour(), now.Minute())
	dayStamp, _ := strconv.Atoi(ds)
	if prevYY >= 0 && (yy < prevYY ||
		yy == prevYY && (mm < prevMM || mm == prevMM && dayStamp < prevStamp)) {
		major++
	}
	stamp := fmt.Sprintf("%d.%02d.%02d-build-%s", major, yy, mm, ds)
	if err := os.WriteFile(path, []byte(stamp+"\n"), 0o644); err != nil {
		return "", err
	}
	return stamp, nil
}

func Atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
