package artifact

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"mime"
	"strings"

	"github.com/eleonorayaya/utena/internal/api"
	"github.com/eleonorayaya/utena/internal/apperror"
	"github.com/eleonorayaya/utena/internal/assignment"
	"github.com/eleonorayaya/utena/internal/grant"
	"github.com/eleonorayaya/utena/internal/model"
)

const DefaultContentType = "application/octet-stream"

type Service struct {
	store       *Store
	objects     Objects
	assignments *assignment.Service
	maxSize     int64
	grants      *grant.Store
}

func NewService(store *Store, objects Objects, assignments *assignment.Service, maxSize int64, grants *grant.Store) *Service {
	return &Service{store: store, objects: objects, assignments: assignments, maxSize: maxSize, grants: grants}
}

func invalid(format string, args ...any) error {
	return apperror.New(apperror.Invalid, fmt.Sprintf(format, args...))
}

func unavailable(err error) error {
	return apperror.Wrap(apperror.Unavailable, "the artifact store is unavailable", err)
}

func (s *Service) Caller(ctx context.Context, header string) (assignment.Caller, error) {
	return s.assignments.Caller(ctx, header)
}

func checkRef(item, name string) error {
	if err := api.ValidateItemID(item); err != nil {
		return invalid("%v", err)
	}
	if err := api.ValidateArtifactName(name); err != nil {
		return invalid("%v", err)
	}
	return nil
}

func contentType(given string) (string, error) {
	given = strings.TrimSpace(given)
	if given == "" {
		return DefaultContentType, nil
	}
	if _, _, err := mime.ParseMediaType(given); err != nil {
		return "", invalid("the content type %q is not a media type", given)
	}
	return given, nil
}

func (s *Service) Add(ctx context.Context, c assignment.Caller, item, name, ctype string, size int64, body io.Reader, resolve []int) (api.Artifact, error) {
	if err := checkRef(item, name); err != nil {
		return api.Artifact{}, err
	}
	ctype, err := contentType(ctype)
	if err != nil {
		return api.Artifact{}, err
	}
	if size < 0 {
		return api.Artifact{}, invalid("an artifact needs a Content-Length")
	}
	if size > s.maxSize {
		return api.Artifact{}, apperror.New(apperror.Conflict, fmt.Sprintf("%s is %d bytes; the server takes at most %d", name, size, s.maxSize))
	}
	if _, err := s.assignments.Item(ctx, c, item); err != nil {
		return api.Artifact{}, err
	}
	if err := s.assignments.PermitContribute(ctx, c, "artifact new", item); err != nil {
		return api.Artifact{}, err
	}
	if missing, err := s.store.NotOpen(ctx, item, name, resolve); err != nil {
		return api.Artifact{}, err
	} else if len(missing) > 0 {
		return api.Artifact{}, invalid("%v: not open comments on %s", missing, name)
	}
	key := model.NewID()
	sum := sha256.New()
	in := &exactReader{r: io.TeeReader(body, sum), left: size}
	if err := s.objects.Put(ctx, key, in, size, ctype); err != nil {
		if in.err != nil {
			return api.Artifact{}, invalid("the body is not the %d bytes its Content-Length says: %v", size, in.err)
		}
		return api.Artifact{}, unavailable(err)
	}
	row, err := s.store.Add(ctx, item, name, model.ArtifactVersion{
		Size: size, ContentType: ctype, SHA256: hexSum(sum), ObjectKey: key, CreatedBy: c.Actor,
	}, AddOptions{Resolve: resolve, Actor: c.Actor, Carry: s.carrier(name)})
	if err != nil {
		return api.Artifact{}, fmt.Errorf("record artifact %s on %s: %w", name, item, err)
	}
	if err := s.grants.ArtifactAttached(ctx, c.Actor, item, name, row.Version); err != nil {
		return api.Artifact{}, err
	}
	return s.toAPI(row), nil
}

func hexSum(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)) }

func (s *Service) List(ctx context.Context, item string) ([]api.Artifact, error) {
	if err := api.ValidateItemID(item); err != nil {
		return nil, invalid("%v", err)
	}
	latest, err := s.store.Latest(ctx, item)
	if err != nil {
		return nil, err
	}
	out := make([]api.Artifact, len(latest))
	for i, l := range latest {
		out[i] = s.withVersions(l.Row, l.Versions)
	}
	return out, nil
}

func (s *Service) Versions(ctx context.Context, item, name string) (api.ArtifactResponse, error) {
	if err := checkRef(item, name); err != nil {
		return api.ArtifactResponse{}, err
	}
	rows, err := s.store.Versions(ctx, item, name)
	if err != nil {
		return api.ArtifactResponse{}, notFound(err, item, name)
	}
	versions := make([]api.Artifact, len(rows))
	for i, r := range rows {
		versions[i] = s.toAPI(r)
	}
	return api.ArtifactResponse{Artifact: s.withVersions(rows[len(rows)-1], len(rows)), Versions: versions}, nil
}

func (s *Service) withVersions(r Row, n int) api.Artifact {
	a := s.toAPI(r)
	a.Versions = &n
	return a
}

func notFound(err error, item, ref string) error {
	if !errors.Is(err, ErrNotFound) {
		return err
	}
	return apperror.New(apperror.NotFound, fmt.Sprintf("%s has no artifact %s", item, ref))
}

func (s *Service) pick(ctx context.Context, item, name string, version int) ([]Row, error) {
	if err := checkRef(item, name); err != nil {
		return nil, err
	}
	if version < 0 {
		return nil, invalid("the version must be a positive integer")
	}
	rows, err := s.store.Versions(ctx, item, name)
	if err != nil {
		return nil, notFound(err, item, name)
	}
	if version == 0 {
		return rows, nil
	}
	for _, r := range rows {
		if r.Version == version {
			return []Row{r}, nil
		}
	}
	return nil, notFound(ErrNotFound, item, fmt.Sprintf("%s@%d", name, version))
}

func (s *Service) Open(ctx context.Context, item, name string, version int) (api.Artifact, io.ReadCloser, error) {
	rows, err := s.pick(ctx, item, name, version)
	if err != nil {
		return api.Artifact{}, nil, err
	}
	row := rows[len(rows)-1]
	body, err := s.objects.Get(ctx, row.ObjectKey)
	if errors.Is(err, ErrNoObject) {
		return api.Artifact{}, nil, apperror.New(apperror.Unavailable, fmt.Sprintf("the bytes of %s@%d are missing from the artifact store", name, row.Version))
	}
	if err != nil {
		return api.Artifact{}, nil, unavailable(err)
	}
	return s.toAPI(row), body, nil
}

func (s *Service) Remove(ctx context.Context, c assignment.Caller, item, name string, version int) error {
	rows, err := s.pick(ctx, item, name, version)
	if err == nil {
		needs := make([]grant.Need, len(rows))
		for i, r := range rows {
			needs[i] = grant.ArtifactDeleteNeed(item, name, r.Version)
		}
		if perr := s.assignments.Checker().Require(ctx, c.Actor, "artifact rm", "artifact", item+"/"+name, needs...); perr != nil {
			return perr
		}
	}
	// Until grants are enforced an agent is still refused here, as before.
	if c.IsAgent() && !s.assignments.Enforcing() {
		return invalid("artifact rm is for the owner, not for an agent")
	}
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.objects.Delete(ctx, r.ObjectKey); err != nil && !errors.Is(err, ErrNoObject) {
			return unavailable(err)
		}
		if err := s.store.DeleteVersion(ctx, r.ID); err != nil {
			return fmt.Errorf("remove %s@%d from %s: %w", name, r.Version, item, err)
		}
	}
	return nil
}

func (s *Service) Ready(ctx context.Context) error { return s.objects.Ready(ctx) }

func (s *Service) toAPI(r Row) api.Artifact {
	return api.Artifact{
		Item: r.Item, Name: r.Name, Version: r.Version, Size: r.Size, ContentType: r.ContentType,
		SHA256: r.SHA256, By: s.assignments.DisplayName(r.CreatedBy), CreatedAt: r.CreatedAt,
	}
}

var (
	errShortBody = errors.New("the body ended early")
	errLongBody  = errors.New("the body is longer")
)

type exactReader struct {
	r    io.Reader
	left int64
	err  error
}

func (e *exactReader) Read(p []byte) (int, error) {
	if e.err != nil {
		return 0, e.err
	}
	if e.left == 0 {
		var one [1]byte
		n, err := e.r.Read(one[:])
		switch {
		case n > 0:
			e.err = errLongBody
		case err == nil:
			return 0, nil
		case errors.Is(err, io.EOF):
			return 0, io.EOF
		default:
			e.err = err
		}
		return 0, e.err
	}
	if int64(len(p)) > e.left {
		p = p[:e.left]
	}
	n, err := e.r.Read(p)
	e.left -= int64(n)
	if errors.Is(err, io.EOF) {
		if e.left > 0 {
			e.err = errShortBody
			return n, e.err
		}
		err = nil
	} else if err != nil {
		e.err = err
	}
	return n, err
}
