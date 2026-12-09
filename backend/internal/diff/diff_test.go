package diff_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tanguy/mydata/backend/internal/diff"
)

func lines(n int, change map[int]string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if s, ok := change[i]; ok {
			b.WriteString(s + "\n")
			continue
		}
		fmt.Fprintf(&b, "line %d\n", i)
	}
	return b.String()
}

func TestUnified(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b string
		want string
	}{
		{
			name: "equal",
			a:    "a\nb\n", b: "a\nb\n",
			want: "",
		},
		{
			name: "one changed line",
			a:    "a\nb\nc\n", b: "a\nB\nc\n",
			want: "--- old\n+++ new\n@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n",
		},
		{
			name: "deletes come before inserts in a change",
			a:    "milk\neggs\nbread\n", b: "milk\ncheese\nbutter\njam\n",
			want: "--- old\n+++ new\n@@ -1,3 +1,4 @@\n milk\n-eggs\n-bread\n+cheese\n+butter\n+jam\n",
		},
		{
			name: "three lines of context",
			a:    lines(10, nil), b: lines(10, map[int]string{5: "five"}),
			want: "--- old\n+++ new\n@@ -2,7 +2,7 @@\n line 2\n line 3\n line 4\n-line 5\n+five\n line 6\n line 7\n line 8\n",
		},
		{
			name: "distant changes make separate hunks",
			a:    lines(20, nil), b: lines(20, map[int]string{1: "one", 20: "twenty"}),
			want: "--- old\n+++ new\n" +
				"@@ -1,4 +1,4 @@\n-line 1\n+one\n line 2\n line 3\n line 4\n" +
				"@@ -17,4 +17,4 @@\n line 17\n line 18\n line 19\n-line 20\n+twenty\n",
		},
		{
			name: "changes at most 6 lines apart share a hunk",
			a:    lines(8, nil), b: lines(8, map[int]string{1: "one", 8: "eight"}),
			want: "--- old\n+++ new\n@@ -1,8 +1,8 @@\n-line 1\n+one\n" +
				" line 2\n line 3\n line 4\n line 5\n line 6\n line 7\n-line 8\n+eight\n",
		},
		{
			name: "changes 7 lines apart make two hunks",
			a:    lines(9, nil), b: lines(9, map[int]string{1: "one", 9: "nine"}),
			want: "--- old\n+++ new\n" +
				"@@ -1,4 +1,4 @@\n-line 1\n+one\n line 2\n line 3\n line 4\n" +
				"@@ -6,4 +6,4 @@\n line 6\n line 7\n line 8\n-line 9\n+nine\n",
		},
		{
			name: "from empty",
			a:    "", b: "x\ny\n",
			want: "--- old\n+++ new\n@@ -0,0 +1,2 @@\n+x\n+y\n",
		},
		{
			name: "to empty",
			a:    "x\ny\n", b: "",
			want: "--- old\n+++ new\n@@ -1,2 +0,0 @@\n-x\n-y\n",
		},
		{
			name: "missing final newline",
			a:    "a\nb\n", b: "a\nb",
			want: "--- old\n+++ new\n@@ -1,2 +1,2 @@\n a\n-b\n+b\n\\ No newline at end of file\n",
		},
		{
			name: "CRLF lines are kept whole; an unterminated context line is marked",
			a:    "a\r\nb\r\nc", b: "a\r\nB\r\nc",
			want: "--- old\n+++ new\n@@ -1,3 +1,3 @@\n a\r\n-b\r\n+B\r\n c\n\\ No newline at end of file\n",
		},
		{
			name: "CRLF to LF changes every line",
			a:    "a\r\nb\r\n", b: "a\nb\n",
			want: "--- old\n+++ new\n@@ -1,2 +1,2 @@\n-a\r\n-b\r\n+a\n+b\n",
		},
		{
			name: "both empty",
			a:    "", b: "",
			want: "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := diff.Unified("old", "new", []byte(tc.a), []byte(tc.b))
			if got != tc.want {
				t.Errorf("Unified:\n got %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestUnifiedLargeInputIsMinimal(t *testing.T) {
	// 5000 lines with every 100th changed: the diff has exactly 50 removals
	// and 50 additions (a minimal diff, computed in reasonable time).
	change := map[int]string{}
	for i := 100; i <= 5000; i += 100 {
		change[i] = fmt.Sprintf("changed %d", i)
	}
	got := diff.Unified("a", "b", []byte(lines(5000, nil)), []byte(lines(5000, change)))
	var minus, plus int
	for _, l := range strings.Split(got, "\n") {
		switch {
		case strings.HasPrefix(l, "---"), strings.HasPrefix(l, "+++"):
		case strings.HasPrefix(l, "-"):
			minus++
		case strings.HasPrefix(l, "+"):
			plus++
		}
	}
	if minus != 50 || plus != 50 {
		t.Errorf("got %d removed and %d added lines, want 50 and 50", minus, plus)
	}
}
