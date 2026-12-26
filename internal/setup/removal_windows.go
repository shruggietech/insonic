//go:build windows

// SPDX-License-Identifier: Apache-2.0
package setup

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/shruggietech/insonic/internal/workspace"
	"golang.org/x/sys/windows"
)

type removalLibrary struct {
	Path      string
	Identity  string
	Manifest  [32]byte
	Directory [3]uint32
}

type removalConsent struct {
	Product   string
	Session   [32]byte
	Libraries []removalLibrary
	Settings  bool
	Confirmed bool
}

func consentFile(c *cache, logPath string) string {
	return filepath.Join(c.root, fmt.Sprintf("removal-%x.json", sha256.Sum256([]byte(strings.ToLower(logPath)))))
}

func removalSession(logPath string) ([32]byte, error) {
	if err := localRemovalPath(logPath); err != nil {
		return [32]byte{}, err
	}
	log, err := os.Open(logPath)
	if err != nil {
		return [32]byte{}, err
	}
	defer log.Close()
	header, err := io.ReadAll(io.LimitReader(log, 2048))
	if err != nil {
		return [32]byte{}, err
	}
	line, _, ok := bytes.Cut(header, []byte{'\n'})
	if !ok {
		return [32]byte{}, errors.New("the current installer log has no session header")
	}
	return sha256.Sum256(line), nil
}

func localRemovalPath(path string) error {
	volume := filepath.VolumeName(path)
	if len(volume) != 2 || volume[1] != ':' || strings.Contains(path[2:], ":") || !filepath.IsAbs(path) {
		return errors.New("selected data must be on a local drive")
	}
	root, _ := windows.UTF16PtrFromString(volume + "\\")
	if windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return errors.New("selected data must be on a fixed local drive")
	}
	return noReparse(path)
}

func directoryIdentity(path string) ([3]uint32, error) {
	var identity [3]uint32
	pointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return identity, err
	}
	handle, err := windows.CreateFile(pointer, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return identity, err
	}
	defer windows.CloseHandle(handle)
	var file windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &file); err != nil {
		return identity, err
	}
	if file.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return identity, errors.New("the managed library folder was redirected")
	}
	return [3]uint32{file.VolumeSerialNumber, file.FileIndexHigh, file.FileIndexLow}, nil
}

func inspectRemovalLibrary(path string) (removalLibrary, error) {
	control := filepath.Join(path, ".insonic")
	if err := localRemovalPath(control); err != nil {
		return removalLibrary{}, err
	}
	manifest, err := readBounded(filepath.Join(control, "workspace.json"), 1<<20)
	if err != nil {
		return removalLibrary{}, err
	}
	w, err := workspace.Open(path)
	if err != nil {
		return removalLibrary{}, errors.New("folder is not a readable insonic library")
	}
	profiles := w.Config.Profiles
	if !strings.EqualFold(w.Control, control) || profiles.Storage.Adapter != "filesystem" ||
		profiles.Catalog.Adapter != "sqlite" || profiles.Graph.Adapter != "ladybugdb" {
		return removalLibrary{}, errors.New("library uses a shared, remote, or separate data location")
	}
	for _, role := range []struct {
		profile workspace.Profile
		key     string
	}{
		{profiles.Storage, "root"}, {profiles.Catalog, "path"}, {profiles.Graph, "path"},
	} {
		value, ok := role.profile.Configuration[role.key].(string)
		if !ok || value == "" || filepath.VolumeName(value) != "" && !filepath.IsAbs(value) {
			return removalLibrary{}, errors.New("library data location cannot be verified")
		}
		if !filepath.IsAbs(value) {
			value = filepath.Join(control, value)
		}
		child, err := filepath.Rel(control, value)
		if err != nil || child == ".." || strings.HasPrefix(child, "..\\") || strings.Contains(child, ":") {
			return removalLibrary{}, errors.New("library data is stored outside its managed folder")
		}
	}
	identity, err := directoryIdentity(control)
	if err != nil {
		return removalLibrary{}, err
	}
	return removalLibrary{path, w.Config.WorkspaceID, sha256.Sum256(manifest), identity}, nil
}

func containedRemovalTarget(path string) error {
	if err := localRemovalPath(path); err != nil {
		return err
	}
	return filepath.WalkDir(path, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name != path && entry.Name() == ".insonic" {
			return errors.New("the selection contains a second managed library")
		}
		pointer, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		attributes, err := windows.GetFileAttributes(pointer)
		if err != nil || attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return errors.New("selected data contains a redirected or unreadable entry")
		}
		return nil
	})
}

// PrepareRemovalData records only explicitly confirmed folders, bound to the
// current product and the current MSI log. It never changes a user's library.
func PrepareRemovalData(logPath, product string) error {
	owner, _ := setupWindow("Removal session "+logPath, nil)
	if owner == 0 || !guidPattern.MatchString(product) || (&nativeEngine{}).State(product) != 5 {
		return errors.New("no interactive installed-product removal is active")
	}
	session, err := removalSession(logPath)
	if err != nil {
		return err
	}
	c, err := openCache(false)
	if err != nil {
		return err
	}
	defer c.close()
	consent := consentFile(c, logPath)
	if err := os.Remove(consent); err != nil && !os.IsNotExist(err) {
		return err
	}
	paths, err := pickLibraryFolders(owner)
	if err != nil || len(paths) == 0 {
		return err
	}
	plan := removalConsent{Product: product, Session: session}
	var scope []string
	seen := make(map[string]bool)
	for _, path := range paths {
		library, err := inspectRemovalLibrary(path)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		target := filepath.Join(path, ".insonic")
		if err := containedRemovalTarget(target); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		key := strings.ToLower(target)
		if !seen[key] {
			seen[key] = true
			plan.Libraries = append(plan.Libraries, library)
			scope = append(scope, target)
		}
	}
	// The dialog must show the entire selection at a readable size.
	list := strings.Join(scope, "\r\n")
	if len(list) > 1100 {
		return errors.New("select fewer libraries so every path fits in the confirmation")
	}
	note := "Permanently delete the following managed library folders after successful uninstall?\r\n\r\n" +
		list + "\r\n\r\nOriginal files outside these folders, other libraries and shared or remote storage will be kept."
	if setupMessage(owner, "Confirm library data selection", note, 0x134) != 6 {
		return nil
	}
	return atomicJSON(consent, plan)
}

func clearRemovalConsent(logPath string) error {
	c, err := openCache(false)
	if err != nil {
		return err
	}
	defer c.close()
	if err := os.Remove(consentFile(c, logPath)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func ResetRemovalData(logPath string) error {
	if err := localRemovalPath(logPath); err != nil {
		return err
	}
	return clearRemovalConsent(logPath)
}

func ConfirmRemovalData(logPath, product string, settings bool) error {
	owner, _ := setupWindow("Removal session "+logPath, nil)
	if owner == 0 || !guidPattern.MatchString(product) || (&nativeEngine{}).State(product) != 5 {
		return errors.New("no interactive installed-product removal is active")
	}
	session, err := removalSession(logPath)
	if err != nil {
		return err
	}
	c, err := openCache(false)
	if err != nil {
		return err
	}
	defer c.close()
	path := consentFile(c, logPath)
	plan := removalConsent{Product: product, Session: session}
	if err := decodeFile(path, &plan); err != nil && !os.IsNotExist(err) {
		return err
	}
	if plan.Product != product || plan.Session != session {
		return errors.New("confirmed libraries belong to a different operation")
	}
	plan.Settings = settings
	plan.Confirmed = true
	return atomicJSON(path, plan)
}

func removeConfirmedLibrary(library removalLibrary) error {
	actual, err := inspectRemovalLibrary(library.Path)
	if err != nil || actual != library {
		return errors.New("library identity or storage changed after confirmation")
	}
	w, err := workspace.Open(library.Path)
	if err != nil {
		return err
	}
	lease, err := w.Lock()
	if err != nil {
		return errors.New("library is in use")
	}
	defer lease.Close()
	root, err := os.OpenRoot(library.Path)
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.Open(".insonic/workspace.json")
	if err != nil {
		return err
	}
	info, statErr := file.Stat()
	file.Close()
	verified, err := os.Stat(filepath.Join(library.Path, ".insonic", "workspace.json"))
	if statErr != nil || err != nil || !os.SameFile(info, verified) {
		return errors.New("library folder changed after confirmation")
	}
	if err := containedRemovalTarget(w.Control); err != nil {
		return err
	}
	return root.RemoveAll(".insonic")
}

func removeElectedSettings() error {
	base, err := windows.KnownFolderPath(windows.FOLDERID_RoamingAppData, 0)
	if err != nil {
		return err
	}
	if err := localRemovalPath(base); err != nil {
		return err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	var failures []error
	for _, target := range []struct {
		name      string
		directory bool
	}{{"insonic/setup-draft.json", false}, {"insonic-desktop.exe", true}} {
		name := target.name
		info, err := root.Lstat(name)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
		} else if (target.directory && !info.IsDir()) || (!target.directory && !info.Mode().IsRegular()) {
			failures = append(failures, fmt.Errorf("%s: expected settings type differs", name))
		} else if err := containedRemovalTarget(filepath.Join(base, name)); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
		} else if err := root.RemoveAll(name); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(failures...)
}

// ApplyRemovalData is invoked only by the successful, full UI removal sequence.
// A committed program uninstall is independent of any subsequent cleanup error.
func ApplyRemovalData(logPath, product string) error {
	if !guidPattern.MatchString(product) || (&nativeEngine{}).State(product) != -1 {
		return errors.New("program removal has not committed")
	}
	session, err := removalSession(logPath)
	if err != nil {
		return err
	}
	c, err := openCache(false)
	if err != nil {
		return err
	}
	defer c.close()
	path := consentFile(c, logPath)
	var plan removalConsent
	if err := decodeFile(path, &plan); err == nil {
		if plan.Product != product || plan.Session != session || !plan.Confirmed {
			return errors.New("confirmed libraries belong to a different operation")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if os.IsNotExist(err) {
		return nil
	} else {
		return err
	}
	var failures []error
	for _, library := range plan.Libraries {
		if err := removeConfirmedLibrary(library); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", library.Path, err))
		}
	}
	if plan.Settings {
		failures = append(failures, removeElectedSettings())
	}
	return errors.Join(failures...)
}
