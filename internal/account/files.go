package account

import (
	"archive/tar"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/files"
)

// What attached files may add to an archive when a library has no bound of its own.
const defaultFileBudget = 2 << 30

// SetFiles gives exports and imports the attached files.
func (s *Service) SetFiles(f *files.Service) { s.files = f }

// MaxImportBytes is the largest archive an import reads: what it always took, and one library's
// worth of attached files, which are read even when this server leaves them out.
func (s *Service) MaxImportBytes() int64 {
	return maxArchiveBytes + s.fileSink(context.Background()).total
}

func (s *Service) fileSink(ctx context.Context) fileSink {
	switch {
	case s.files == nil:
		return fileSink{}
	case s.files.MaxBytes() <= 0:
		return fileSink{total: defaultFileBudget} // files are turned off: read them, store nothing
	}
	total := s.files.LibraryBytes()
	if total <= 0 {
		total = defaultFileBudget
	}
	return fileSink{maxFile: s.files.MaxBytes(), total: total,
		stage: func(data []byte) (files.Staged, error) { return s.files.Stage(ctx, data) }}
}

// exportedFile is content to put in an archive.
type exportedFile struct {
	sum  []byte
	size int64
}

// addFiles records the files of a library and returns their content by SHA.
func (s *Service) addFiles(ctx context.Context, w *writer, libraryID uuid.UUID, copies map[uuid.UUID]bool) (map[string]exportedFile, error) {
	out := map[string]exportedFile{}
	if s.files == nil {
		return out, nil
	}
	kept, err := s.files.OfLibrary(ctx, libraryID)
	if err != nil {
		return nil, err
	}
	for _, f := range kept {
		row := attachmentRow{Role: f.Role, Name: f.Name, File: hex.EncodeToString(f.Sum)}
		switch {
		case f.Target.Place != uuid.Nil:
			row.Place = f.Target.Place.String()
		case copies[f.Target.Instance]:
			row.Instance = f.Target.Instance.String()
		default:
			continue
		}
		if err := w.add("attachment", row); err != nil {
			return nil, err
		}
		out[row.File] = exportedFile{f.Sum, f.Size}
	}
	return out, nil
}

// writeFiles streams the content into the archive, never holding a whole file in memory.
func (s *Service) writeFiles(ctx context.Context, tw *tar.Writer, content map[string]exportedFile, written map[string]bool) error {
	for sha, f := range content {
		if written["files/"+sha] {
			continue
		}
		rc, err := s.files.Content(ctx, f.sum)
		if err != nil {
			continue // a missing file must not fail the export
		}
		err = tw.WriteHeader(&tar.Header{Name: "files/" + sha, Mode: 0o600, Size: f.size, ModTime: time.Now()})
		if err == nil {
			_, err = io.CopyN(tw, rc, f.size)
		}
		_ = rc.Close()
		if err != nil {
			return fmt.Errorf("account: export file: %w", err)
		}
		written["files/"+sha] = true
	}
	return nil
}

// importFile keeps a file of the archive with its new copy or place. One this server refuses is
// counted, not fatal: the rest of the library is worth having.
func (s *Service) importFile(ctx context.Context, a *archive, raw json.RawMessage, instances, places map[string]uuid.UUID, rep *ImportReport) error {
	var r attachmentRow
	if json.Unmarshal(raw, &r) != nil {
		return ErrArchive
	}
	target := files.Target{Instance: instances[r.Instance], Place: places[r.Place]}
	if (target.Instance == uuid.Nil) == (target.Place == uuid.Nil) {
		return fmt.Errorf("%w: a file belongs to one copy or place", ErrArchive)
	}
	staged, ok := a.files[r.File]
	if !ok || s.files == nil {
		rep.FilesSkipped++
		return nil
	}
	_, err := s.files.Attach(ctx, target, r.Role, r.Name, staged)
	switch {
	case errors.Is(err, files.ErrInvalid), errors.Is(err, files.ErrType), errors.Is(err, files.ErrQuota),
		errors.Is(err, files.ErrTooLarge), errors.Is(err, files.ErrNotPicture):
		rep.FilesSkipped++
	case err != nil:
		return fmt.Errorf("account: import file: %w", err)
	default:
		rep.Files++
	}
	return nil
}
