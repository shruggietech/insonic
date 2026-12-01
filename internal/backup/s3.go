// SPDX-License-Identifier: Apache-2.0
package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shruggietech/insonic/internal/artifact"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/diagnostics"
	"github.com/shruggietech/insonic/internal/workspace"
)

type s3Bundle struct {
	store  *artifact.S3
	config artifact.S3Config
}

func IsS3Bundle(locator string) bool { return strings.HasPrefix(locator, "s3://") }

func s3Profile(p workspace.Profile) (artifact.S3Config, error) {
	var config artifact.S3Config
	if p.Adapter != "s3" {
		return config, contracts.Fail("unsupported_capability")
	}
	raw, err := json.Marshal(p.Configuration)
	if err != nil || json.Unmarshal(raw, &config) != nil {
		return config, contracts.Fail("invalid_request")
	}
	return config, nil
}

func overlappingS3(a, b artifact.S3Config) bool {
	aURL, aErr := url.Parse(a.Endpoint)
	bURL, bErr := url.Parse(b.Endpoint)
	if aErr != nil || bErr != nil || aURL.Scheme != bURL.Scheme || !strings.EqualFold(aURL.Hostname(), bURL.Hostname()) || endpointPort(aURL) != endpointPort(bURL) || a.Bucket != b.Bucket {
		return false
	}
	left, right := strings.TrimSuffix(a.Prefix, "/"), strings.TrimSuffix(b.Prefix, "/")
	return left == "" || right == "" || left == right || strings.HasPrefix(left, right+"/") || strings.HasPrefix(right, left+"/")
}

func endpointPort(endpoint *url.URL) string {
	if port := endpoint.Port(); port != "" {
		return port
	}
	if endpoint.Scheme == "https" {
		return "443"
	}
	return "80"
}

func checkSourceOverlap(profiles []workspace.Profile, target artifact.S3Config) error {
	for _, profile := range profiles {
		if profile.Adapter == "s3" {
			config, err := s3Profile(profile)
			if err != nil {
				return err
			}
			if overlappingS3(config, target) {
				return contracts.Condition("conflict", "backup_storage_overlap")
			}
		}
	}
	return nil
}

func openS3Bundle(ctx context.Context, w *workspace.Workspace, provider contracts.SecretProvider, locator string) (*s3Bundle, error) {
	location, err := url.Parse(locator)
	if err != nil || location.Scheme != "s3" || location.Host == "" || location.User != nil || location.RawQuery != "" || location.ForceQuery || location.Fragment != "" || strings.ContainsAny(location.Host, ":@") {
		return nil, contracts.Fail("invalid_request")
	}
	prefix := strings.TrimSuffix(strings.TrimPrefix(location.Path, "/"), "/")
	if prefix == "" {
		return nil, contracts.Fail("invalid_request")
	}
	active, err := s3Profile(w.Config.Profiles.Storage)
	if err != nil {
		return nil, err
	}
	config := active
	config.Bucket, config.Prefix = location.Host, prefix
	if overlappingS3(active, config) {
		return nil, contracts.Condition("conflict", "backup_storage_overlap")
	}
	store, err := artifact.NewS3(ctx, config, provider, nil)
	if err != nil {
		return nil, err
	}
	return &s3Bundle{store, config}, nil
}

func (b *s3Bundle) open(ctx context.Context, key string) (io.ReadCloser, error) {
	ctx = diagnostics.WithBackupS3Side(ctx, "bundle")
	p := catalog.Publication{Key: key}
	stat, err := b.store.Stat(ctx, p)
	if err != nil {
		return nil, err
	}
	p.Size, p.Version = stat.Size, stat.Version
	return b.store.OpenRange(ctx, p, 0, p.Size)
}

func s3CatalogKey(digest string) (string, error) {
	if decoded, err := hex.DecodeString(digest); err != nil || len(decoded) != sha256.Size || digest != strings.ToLower(digest) {
		return "", contracts.Fail("invalid_request")
	}
	return "catalog/" + digest + ".json", nil
}

func (b *s3Bundle) read(ctx context.Context, manifest string) (Manifest, catalog.Snapshot, error) {
	m, snap, err := readBundleInput(ctx, bundleInput{
		open: func(key string) (io.ReadCloser, error) {
			if key == "manifest.json" {
				key = manifest
			}
			return b.open(ctx, key)
		},
		catalog: func(m Manifest) (io.ReadCloser, error) {
			if m.Mode != "self-contained" {
				return nil, contracts.Fail("invalid_request")
			}
			key, err := s3CatalogKey(m.CatalogSHA256)
			if err != nil {
				return nil, err
			}
			return b.open(ctx, key)
		},
	}, false)
	return m, snap, err
}

func InspectS3(ctx context.Context, w *workspace.Workspace, provider contracts.SecretProvider, locator string) (Manifest, error) {
	b, err := openS3Bundle(ctx, w, provider, locator)
	if err != nil {
		return Manifest{}, err
	}
	defer b.store.Close()
	m, _, err := b.read(ctx, "manifest.json")
	if err != nil {
		return m, err
	}
	return m, b.verifyArtifacts(ctx, m)
}

func (b *s3Bundle) verifyArtifacts(ctx context.Context, m Manifest) error {
	var objects []catalog.Publication
	seen := map[string]int64{}
	for _, entry := range m.Artifacts {
		object := backupPublication(entry)
		if size, ok := seen[object.Digest]; ok {
			if size != object.Size {
				return contracts.Fail("conflict")
			}
			continue
		}
		seen[object.Digest] = object.Size
		objects = append(objects, object)
	}
	return eachCloudObject(ctx, len(objects), func(ctx context.Context, index int) error {
		return artifact.Verify(diagnostics.WithBackupS3Side(ctx, "bundle"), b.store, objects[index])
	})
}

func RestoreS3(ctx context.Context, w *workspace.Workspace, provider contracts.SecretProvider, locator string) (Manifest, error) {
	b, err := openS3Bundle(ctx, w, provider, locator)
	if err != nil {
		return Manifest{}, err
	}
	defer b.store.Close()
	return restoreBundleWithIO(ctx, w, provider, "", realFiles(), b)
}

func CreateS3(ctx context.Context, w *workspace.Workspace, store *catalog.Store, provider contracts.SecretProvider, o CreateOptions) (m Manifest, result error) {
	defer func() { result = fail(result) }()
	if o.Mode == "" {
		o.Mode = "self-contained"
	}
	if o.Mode != "self-contained" || !contracts.ValidID(o.ID) {
		return m, contracts.Fail("invalid_request")
	}
	b, err := openS3Bundle(ctx, w, provider, o.Directory)
	if err != nil {
		return m, err
	}
	defer b.store.Close()
	if _, err = b.store.Stat(ctx, catalog.Publication{Key: "manifest.json"}); err == nil {
		m, _, err = b.read(ctx, "manifest.json")
		if err != nil || m.ID != o.ID || m.WorkspaceID != w.Config.WorkspaceID {
			return m, contracts.Fail("conflict")
		}
		// A marker records the earlier commit. Recheck the stored bytes before
		// reporting the bundle as usable or releasing any remaining source pins.
		if err := b.verifyArtifacts(ctx, m); err != nil {
			return m, err
		}
		if err := store.ReleaseBackupID(ctx, m.ID); err != nil {
			return m, err
		}
		return m, cleanupS3Progress(w, m, realFiles())
	} else if contracts.SafeError(err).Reason != "artifact_missing" {
		return m, err
	}
	ctx, finish, err := transfer(ctx, store, contracts.ID())
	if err != nil {
		return m, err
	}
	defer finish()
	m, pubs, manifestJSON, err := prepareS3Capture(ctx, w, store, b, o)
	if err != nil {
		return m, err
	}
	ops := realFiles()
	progress, err := restoreProgressDirectory(w, m.ID)
	if err != nil {
		return m, err
	}
	identity, err := digest(b.config)
	if err != nil {
		return m, err
	}
	if err := copyBackupPublications(ctx, w, provider, m, b, progress, identity, ops); err != nil {
		return m, err
	}
	if err := b.putMetadata(ctx, "manifest.json", manifestJSON); err != nil {
		return m, err
	}
	if err := store.ReleaseBackup(ctx, o.ID, pubs); err != nil {
		return m, err
	}
	return m, cleanupS3Progress(w, m, ops)
}

func cleanupS3Progress(w *workspace.Workspace, m Manifest, ops fileOperations) error {
	parent := filepath.Join(w.Control, "backup-restore-progress")
	progress := filepath.Join(parent, m.ID)
	if _, err := os.Lstat(progress); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return fail(err)
	}
	for _, dir := range []string{parent, progress} {
		if err := workspace.SecureDirectory(dir, false); err != nil {
			return err
		}
	}
	var cleanup error
	for _, object := range m.Artifacts {
		cleanup = cleanupError(cleanup, ops.remove(filepath.Join(progress, object.Publication.ID+".json")))
	}
	return cleanupError(cleanup, ops.remove(progress))
}

// A preparing marker binds an interrupted request to its original capture.
// The published manifest is a separate commit marker for readers.
func prepareS3Capture(ctx context.Context, w *workspace.Workspace, store *catalog.Store, b *s3Bundle, o CreateOptions) (Manifest, []catalog.Publication, []byte, error) {
	const preparing = "preparing.json"
	if _, err := b.store.Stat(ctx, catalog.Publication{Key: preparing}); err == nil {
		m, _, err := b.read(ctx, preparing)
		if err != nil {
			return m, nil, nil, err
		}
		if m.ID != o.ID || m.WorkspaceID != w.Config.WorkspaceID {
			return m, nil, nil, contracts.Fail("conflict")
		}
		if err := checkSourceOverlap(m.SourceProfiles, b.config); err != nil {
			return m, nil, nil, err
		}
		pubs := make([]catalog.Publication, len(m.Artifacts))
		for index, object := range m.Artifacts {
			pubs[index] = object.Publication
		}
		if err := store.PinBackup(ctx, m.ID, pubs); err != nil {
			return m, nil, nil, err
		}
		manifest, err := json.Marshal(m)
		return m, pubs, manifest, err
	} else if contracts.SafeError(err).Reason != "artifact_missing" {
		return Manifest{}, nil, nil, err
	}
	m, snap, pubs, _, err := captureBackup(ctx, w, store, o)
	if err != nil {
		return m, nil, nil, err
	}
	if err := checkSourceOverlap(m.SourceProfiles, b.config); err != nil {
		return m, nil, nil, err
	}
	if err := catalog.ValidateSnapshot(ctx, snap); err != nil {
		return m, nil, nil, err
	}
	catalogJSON, err := json.Marshal(snap)
	if err != nil {
		return m, nil, nil, contracts.Fail("invalid_request")
	}
	catalogHash := sha256.Sum256(catalogJSON)
	m.CatalogSHA256 = hex.EncodeToString(catalogHash[:])
	key, err := s3CatalogKey(m.CatalogSHA256)
	if err != nil {
		return m, nil, nil, err
	}
	m.Digest, err = manifestDigest(m)
	if err != nil {
		return m, nil, nil, err
	}
	manifest, err := json.Marshal(m)
	if err != nil {
		return m, nil, nil, contracts.Fail("invalid_request")
	}
	if err := b.putMetadata(ctx, key, catalogJSON); err != nil {
		return m, nil, nil, err
	}
	if err := b.putMetadata(ctx, preparing, manifest); err != nil {
		return m, nil, nil, err
	}
	return m, pubs, manifest, nil
}

func (b *s3Bundle) putMetadata(ctx context.Context, key string, data []byte) error {
	h := sha256.Sum256(data)
	ctx = diagnostics.WithBackupS3Side(ctx, "destination")
	return b.store.PutBackupMarker(ctx, catalog.Publication{Key: key, Size: int64(len(data)), Digest: hex.EncodeToString(h[:])}, data)
}

func backupPublication(object Object) catalog.Publication {
	p := object.Publication
	return catalog.Publication{ID: p.ID, Key: object.File, Digest: p.Digest, Size: p.Size, State: "pending"}
}

func copyBackupPublications(ctx context.Context, w *workspace.Workspace, provider contracts.SecretProvider, m Manifest, b *s3Bundle, progress, identity string, ops fileOperations) error {
	profiles := map[string]workspace.Profile{}
	for _, profile := range m.SourceProfiles {
		profiles[profile.ID+":"+strconv.FormatInt(profile.Revision, 10)] = profile
	}
	stores := map[string]artifact.Store{}
	defer func() {
		for _, store := range stores {
			store.Close()
		}
	}()
	type copyTask struct {
		source artifact.Store
		object Object
	}
	var tasks []copyTask
	copied := map[string]int64{}
	for _, object := range m.Artifacts {
		p := object.Publication
		if size, ok := copied[p.Digest]; ok {
			if size != p.Size {
				return contracts.Fail("conflict")
			}
			continue
		}
		key := p.ProfileID + ":" + strconv.FormatInt(p.ProfileRevision, 10)
		source := stores[key]
		if source == nil {
			var err error
			source, err = openStorage(ctx, profiles[key], "", provider)
			if err != nil {
				return err
			}
			stores[key] = source
		}
		tasks = append(tasks, copyTask{source, object})
		copied[p.Digest] = p.Size
	}
	transfer := &s3BundleTransfer{control: w.Control, progress: progress, bundle: m.ID, destination: identity, files: ops}
	return eachCloudObject(ctx, len(tasks), func(ctx context.Context, index int) error {
		task := tasks[index]
		_, err := transfer.copy(ctx, task.source, task.object.Publication, b.store, backupPublication(task.object))
		return err
	})
}

func eachCloudObject(ctx context.Context, count int, work func(context.Context, int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	queue := make(chan int)
	var workers sync.WaitGroup
	for range min(4, count) {
		workers.Go(func() {
			for index := range queue {
				if err := retryCloudObject(ctx, index, work); err != nil {
					cancel(err)
					return
				}
			}
		})
	}
send:
	for index := range count {
		select {
		case queue <- index:
		case <-ctx.Done():
			break send
		}
	}
	close(queue)
	workers.Wait()
	return context.Cause(ctx)
}

func retryCloudObject(ctx context.Context, index int, work func(context.Context, int) error) error {
	delays := [...]time.Duration{100 * time.Millisecond, 250 * time.Millisecond}
	for attempt := 0; ; attempt++ {
		if ctx.Err() != nil {
			return context.Cause(ctx)
		}
		attemptContext := diagnostics.WithBackupS3Object(ctx, index+1, attempt+1)
		err := work(attemptContext, index)
		if err == nil {
			return nil
		}
		retryable := artifact.IsTransientS3Failure(err) && contracts.SafeError(err).Reason != "backup_cleanup"
		if attempt == len(delays) || !retryable {
			class := "terminal"
			if retryable {
				class = "exhausted"
			}
			diagnostics.TraceBackupS3Failure(attemptContext, "object", class, 0)
			return err
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-time.After(delays[attempt]):
		}
	}
}

type s3BundleTransfer struct {
	control, progress, bundle, destination string
	files                                  fileOperations
	scratch                                sync.Mutex
}

func (t *s3BundleTransfer) copy(ctx context.Context, source artifact.Store, original catalog.Publication, destination artifact.Store, target catalog.Publication) (catalog.Publication, error) {
	target, err := loadRestoreProgress(t.progress, t.bundle, t.destination, target)
	if err != nil {
		diagnostics.TraceBackupS3Failure(ctx, "local-progress", "local", 0)
		return target, err
	}
	if target.UploadID != "" {
		targetContext := diagnostics.WithBackupS3Side(ctx, "destination")
		stat, err := destination.Stat(targetContext, target)
		if err == nil {
			if target.Version == "" {
				target.Version = stat.Version
			}
			target.State = "available"
			return target, artifact.Verify(targetContext, destination, target)
		}
		if contracts.SafeError(err).Reason != "artifact_missing" {
			return target, err
		}
	} else {
		copied, err := artifact.CopyVerified(ctx, source, original, destination, target)
		if err == nil {
			copied.State = "available"
			return copied, nil
		}
		if contracts.SafeError(err).Code != "unsupported_capability" {
			return target, err
		}
	}
	// Copy-capable stores may work in parallel. A fallback occupies at most
	// one local object file across all transfers.
	t.scratch.Lock()
	defer t.scratch.Unlock()
	if ctx.Err() != nil {
		return target, contracts.Fail("cancelled")
	}
	return t.stage(ctx, source, original, destination, target)
}

func (t *s3BundleTransfer) stage(ctx context.Context, source artifact.Store, original catalog.Publication, destination artifact.Store, target catalog.Publication) (out catalog.Publication, err error) {
	out = target
	body, err := source.OpenRange(diagnostics.WithBackupS3Side(ctx, "source"), original, 0, original.Size)
	if err != nil {
		return out, err
	}
	defer body.Close()
	file, err := t.files.createTemp(t.control, ".s3-backup-object-*")
	if err != nil {
		diagnostics.TraceBackupS3Failure(ctx, "local-spool", "local", 0)
		return out, fail(err)
	}
	defer func() {
		err = cleanupError(err, t.files.closeFile(file))
		err = cleanupError(err, t.files.remove(file.Name()))
		if err != nil && contracts.SafeError(err).Reason == "backup_cleanup" {
			diagnostics.TraceBackupS3Failure(ctx, "local-spool", "local", 0)
		}
	}()
	if err := hashStream(ctx, outputWriter{t.files, file}, body, original.Size, original.Digest); err != nil {
		return out, err
	}
	if err := t.files.syncFile(file); err != nil {
		diagnostics.TraceBackupS3Failure(ctx, "local-spool", "local", 0)
		return out, fail(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		diagnostics.TraceBackupS3Failure(ctx, "local-spool", "local", 0)
		return out, fail(err)
	}
	publish := destination.PublishImmutable
	if s3, ok := destination.(*artifact.S3); ok {
		publish = s3.PublishBackupImmutable
	}
	save := func(p catalog.Publication) (catalog.Publication, error) {
		saved, err := saveRestoreProgressWithIO(t.files, t.progress, t.bundle, t.destination, p)
		if err != nil {
			diagnostics.TraceBackupS3Failure(ctx, "local-progress", "local", 0)
		}
		return saved, err
	}
	targetContext := diagnostics.WithBackupS3Side(ctx, "destination")
	out, err = publish(targetContext, target, file, save)
	if err != nil {
		return out, err
	}
	out.State = "available"
	if err := artifact.Verify(targetContext, destination, out); err != nil {
		return out, err
	}
	return save(out)
}
