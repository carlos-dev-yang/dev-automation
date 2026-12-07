package domain

import (
	"io/fs"
	"strings"
)

func ValidSourcePath(p string) bool {
	return p != "." && fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00") && !strings.EqualFold(p, ".git") && !strings.HasPrefix(strings.ToLower(p), ".git/")
}

// ChangesWithinScope compares literal repository-relative filenames without glob expansion.
func ChangesWithinScope(changed, declared []string) bool {
	allowed := map[string]bool{}
	for _, p := range declared {
		if !ValidSourcePath(p) {
			return false
		}
		allowed[p] = true
	}
	for _, p := range changed {
		if !ValidSourcePath(p) || !allowed[p] {
			return false
		}
	}
	return true
}

func validDeclaredPaths(paths []string) bool {
	seen := map[string]bool{}
	for _, p := range paths {
		if !ValidSourcePath(p) || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}
