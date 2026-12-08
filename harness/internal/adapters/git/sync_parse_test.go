package git

import (
	"errors"
	"strings"
	"testing"

	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
)

func TestSyncObservationRequiresExactSingleRefProof(t *testing.T) {
	oid := strings.Repeat("a", 40)
	ref := "refs/heads/codex/run-one"
	for _, body := range []string{
		"", oid + "\t" + ref + "-other\n", oid + "\t" + ref + "\n" + oid + "\t" + ref + "\n",
		"HEAD\t" + ref + "\n", "fatal: cannot connect\n",
	} {
		if _, err := parseRemoteRef([]byte(body), 0, ref); !errors.Is(err, domain.ErrEvidenceUnavailable) {
			t.Fatalf("invalid observation accepted: %q %v", body, err)
		}
	}
	for _, exit := range []int{1, 128} {
		if _, err := parseRemoteRef(nil, exit, ref); err == nil {
			t.Fatal("connection failure treated as absent ref", exit)
		}
	}
	refspec := oid + ":" + ref
	for _, body := range []string{
		"Done\n", "*\t" + oid + ":refs/heads/other\t[new branch]\n",
		"+\t" + refspec + "\tforced update\n", "-\t" + refspec + "\tdeleted\n",
		"*\t" + refspec + "\t[new branch]\n*\t" + refspec + "\t[new branch]\n",
		"!\t" + refspec + "\trejected\n",
	} {
		if err := parsePush([]byte(body), 0, refspec); err == nil {
			t.Fatalf("missing/foreign/forced proof accepted: %q", body)
		}
	}
}
