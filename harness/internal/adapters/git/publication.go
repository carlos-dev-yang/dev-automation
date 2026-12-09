package git

import (
	"context"
	"github.com/carlos-dev-yang/dev-automation/harness/internal/domain"
	"strings"
)

// ReadPublicationFiles reads bounded regular blobs from the reviewed commit,
// never the mutable working tree. Symlinks/submodules are unsupported.
func (c *Client) ReadPublicationFiles(ctx context.Context, p domain.Project, oid, prefix string) ([]domain.PublicationFile, error) {
	if !ValidOID(oid) || !domain.ValidSourcePath(prefix) {
		return nil, domain.ErrInvalidRequest
	}
	_, common, err := c.identity(ctx, p.RepoPath)
	if err != nil {
		return nil, err
	}
	if common != p.CommonDir {
		return nil, domain.ErrConflict
	}
	resolvedRaw, err := c.read(ctx, p.RepoPath, "--no-replace-objects", "rev-parse", "--verify", "--end-of-options", oid+"^{commit}")
	resolved := strings.TrimSpace(string(resolvedRaw))
	if err != nil {
		return nil, err
	}
	if resolved != oid {
		return nil, domain.ErrConflict
	}
	raw, err := c.read(ctx, p.RepoPath, "--no-replace-objects", "ls-tree", "-rz", "--full-tree", oid, "--", prefix)
	if err != nil {
		return nil, err
	}
	entries := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	if len(entries) > 4096 {
		return nil, domain.ErrInvalidRequest
	}
	files := []domain.PublicationFile{}
	total := 0
	for _, entry := range entries {
		header, path, ok := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !ok || len(fields) != 3 || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") || !ValidOID(fields[2]) || !domain.ValidSourcePath(path) || (path != prefix && !strings.HasPrefix(path, prefix+"/")) {
			return nil, domain.ErrUnsupported
		}
		data, err := c.read(ctx, p.RepoPath, "--no-replace-objects", "cat-file", "blob", fields[2])
		if err != nil {
			return nil, err
		}
		total += len(data)
		if total > 64<<20 {
			return nil, domain.ErrInvalidRequest
		}
		files = append(files, domain.PublicationFile{Path: path, Data: data})
	}
	return files, nil
}
