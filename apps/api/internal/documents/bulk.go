package documents

import (
	"context"
	"fmt"
	"log/slog"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"github.com/dsek-lth/web/apps/api/internal/apitypes"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/storage"
)

// Bulk folder upload of meeting documents: a chosen folder is one meeting,
// its files go straight into the meeting folder, and files in a subfolder
// go into a subfolder of the same name and get that as their group.

// MaxBulkFiles and MaxBulkBytes limit one bulk upload.
const (
	MaxBulkFiles = 200
	MaxBulkBytes = 250 * 1024 * 1024
)

// ignoredBulkFileNames, ...DirectoryNames and the prefixes are OS, editor,
// VCS and sidecar files a chosen folder may hold; they're left out.
var (
	ignoredBulkFileNames = map[string]bool{
		".ds_store": true, "thumbs.db": true, "ehthumbs.db": true, "desktop.ini": true,
		".directory": true, ".apdisk": true, ".volumeicon.icns": true, ".lsoverride": true,
		"icon\r": true, "_groups.json": true, "_folder-preserver": true, ".gitignore": true,
		".gitattributes": true, ".gitmodules": true,
	}
	ignoredBulkDirectoryNames = map[string]bool{
		"__macosx": true, ".appledouble": true, ".spotlight-v100": true, ".trashes": true,
		".fseventsd": true, ".temporaryitems": true, ".localized": true, ".git": true,
		".svn": true, ".hg": true, ".idea": true, ".vscode": true, "$recycle.bin": true,
		"system volume information": true, "lost+found": true,
	}
	ignoredBulkFilePrefixes      = []string{"._", "~$", ".~lock."}
	ignoredBulkDirectoryPrefixes = []string{".trash-"}
	reservedBulkNames            = map[string]bool{groupsFile: true, "_folder-preserver": true}
)

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// IsIgnoredBulkPath reports whether a file at this path inside the chosen
// folder is left out of a bulk upload.
func IsIgnoredBulkPath(relativePath string) bool {
	parts := strings.Split(relativePath, "/")
	for i, part := range parts {
		normalized := strings.ToLower(part)
		if ignoredBulkDirectoryNames[normalized] ||
			hasAnyPrefix(normalized, ignoredBulkDirectoryPrefixes) {
			return true
		}
		if i == len(parts)-1 &&
			(ignoredBulkFileNames[normalized] || hasAnyPrefix(normalized, ignoredBulkFilePrefixes)) {
			return true
		}
	}
	return false
}

var errBulkTooLarge = invalidf("the files are larger than %d MB together", MaxBulkBytes/1024/1024)

// bulkTarget is where one file of a bulk upload goes.
type bulkTarget struct {
	// index is the file's position in the request.
	index        int
	relativePath string
	group        string
	key          string
	name         string
}

type bulkPlan struct {
	meeting, folder, bucket, createPolicy string
	targets                               []bulkTarget
}

// planBulk checks a bulk upload's paths (each "<meeting>/<file>" or
// "<meeting>/<group>/<file>", relative to the chosen folder) and works out
// every file's key.
func (s *Service) planBulk(uploadType string, year int, paths []string) (*bulkPlan, error) {
	if uploadType != UploadMeeting && uploadType != UploadSRD {
		return nil, invalidf("unknown upload type %q", uploadType)
	}
	type parsedPath struct {
		index                        int
		relativePath, meeting, group string
		fileName                     string
	}
	var parsed []parsedPath
	for i, path := range paths {
		if IsIgnoredBulkPath(path) {
			continue
		}
		if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, `\`) {
			return nil, invalidf("invalid path %q", path)
		}
		parts := strings.Split(path, "/")
		for _, part := range parts {
			if part == "" || part == "." || part == ".." {
				return nil, invalidf("invalid path %q", path)
			}
		}
		if len(parts) < 2 {
			return nil, invalidf("invalid path %q", path)
		}
		if len(parts) > 3 {
			return nil, invalidf(
				"%q is nested too deep: files may only be in the folder or one subfolder",
				path,
			)
		}
		pp := parsedPath{
			index:        i,
			relativePath: path,
			meeting:      parts[0],
			fileName:     parts[len(parts)-1],
		}
		if len(parts) == 3 {
			pp.group = parts[1]
		}
		parsed = append(parsed, pp)
	}
	if len(parsed) == 0 {
		return nil, invalidf("no files to upload")
	}
	if len(parsed) > MaxBulkFiles {
		return nil, invalidf("at most %d files at once", MaxBulkFiles)
	}
	for _, p := range parsed[1:] {
		if p.meeting != parsed[0].meeting {
			return nil, invalidf("the files are from more than one folder")
		}
	}
	meeting := strings.TrimSpace(parsed[0].meeting)
	if meeting == "" || !isSafePathSegment(meeting) {
		return nil, invalidf("invalid folder %q", parsed[0].meeting)
	}
	bucket, folder, createPolicy, err := s.uploadTarget(uploadType, year, meeting)
	if err != nil {
		return nil, err
	}

	plan := &bulkPlan{meeting: meeting, folder: folder, bucket: bucket, createPolicy: createPolicy}
	keys := make(map[string]bool, len(parsed))
	for _, entry := range parsed {
		group := strings.TrimSpace(entry.group)
		if entry.group != "" && group == "" {
			return nil, invalidf("invalid group name %q", entry.group)
		}
		if group != "" && (utf8.RuneCountInString(group) > 80 || !isSafePathSegment(group) ||
			reservedBulkNames[group]) {
			return nil, invalidf("invalid group name %q", group)
		}
		name := strings.TrimSuffix(entry.fileName, path.Ext(entry.fileName))
		filename := storage.PreparedFilename(name, entry.fileName)
		if reservedBulkNames[entry.fileName] || reservedBulkNames[filename] {
			return nil, invalidf("%q is a reserved file name", entry.fileName)
		}
		prefix := folder
		if group != "" {
			prefix += "/" + group
		}
		key := prefix + "/" + filename
		if keys[key] {
			return nil, invalidf(
				"%q would overwrite another file in the folder",
				entry.relativePath,
			)
		}
		keys[key] = true
		plan.targets = append(plan.targets, bulkTarget{
			index:        entry.index,
			relativePath: entry.relativePath,
			group:        group,
			key:          key,
			name:         filename,
		})
	}
	return plan, nil
}

// MeetingBulkConflictsInput is the files a bulk upload would store.
type MeetingBulkConflictsInput struct {
	Type  MeetingUploadType `json:"type"`
	Year  int               `json:"year"`
	Paths []string          `json:"paths"           maxItems:"1000" doc:"Each file's path inside the chosen folder's parent, \"<meeting>/<file>\" or \"<meeting>/<group>/<file>\"."`
	Sizes []int64           `json:"sizes,omitempty"                 doc:"Each file's size in bytes, in the order of paths, to check the total against the limit."`
}

// MeetingBulkConflicts is which files of a bulk upload already exist.
type MeetingBulkConflicts struct {
	Meeting   string   `json:"meeting"   doc:"The meeting folder the files go into."`
	Files     int      `json:"files"     doc:"How many files would be uploaded, OS and editor files left out."`
	Groups    []string `json:"groups"    doc:"The groups the subfolders become, in the order first seen."`
	Conflicts []string `json:"conflicts" doc:"The paths, as sent, of files that already exist."`
}

// BulkConflicts checks a bulk upload without storing anything: the paths
// (and, given the sizes, the total) like BulkUpload does, which meeting
// and groups the files go to, and which already exist, so the uploader can
// choose to overwrite or skip each. Needs the bucket's create policy.
func (s *Service) BulkConflicts(
	ctx context.Context,
	input MeetingBulkConflictsInput,
) (*MeetingBulkConflicts, error) {
	plan, err := s.planBulk(string(input.Type), input.Year, input.Paths)
	if err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, plan.createPolicy); err != nil {
		return nil, err
	}
	if len(input.Sizes) > 0 {
		if len(input.Sizes) != len(input.Paths) {
			return nil, invalidf("%d sizes for %d paths", len(input.Sizes), len(input.Paths))
		}
		var total int64
		for _, t := range plan.targets {
			total += input.Sizes[t.index]
		}
		if total > MaxBulkBytes {
			return nil, errBulkTooLarge
		}
	}
	out := &MeetingBulkConflicts{
		Meeting: plan.meeting, Files: len(plan.targets), Groups: []string{}, Conflicts: []string{},
	}
	for _, t := range plan.targets {
		if t.group != "" && !slices.Contains(out.Groups, t.group) {
			out.Groups = append(out.Groups, t.group)
		}
	}
	for _, t := range plan.targets {
		exists, err := s.store.Exists(ctx, plan.bucket, t.key)
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", t.key, err)
		}
		if exists {
			out.Conflicts = append(out.Conflicts, t.relativePath)
		}
	}
	return out, nil
}

// BulkFailureReason is why a file of a bulk upload wasn't stored.
type BulkFailureReason string

const (
	BulkFailureExists BulkFailureReason = "exists"
	BulkFailureError  BulkFailureReason = "error"
)

func (BulkFailureReason) Schema(r huma.Registry) *huma.Schema {
	return apitypes.EnumSchema(
		r,
		"MeetingBulkFailureReason",
		string(BulkFailureExists),
		string(BulkFailureError),
	)
}

// MeetingBulkFailure is a file of a bulk upload that wasn't stored.
type MeetingBulkFailure struct {
	Path   string            `json:"path"   doc:"The file's path, as sent."`
	Reason BulkFailureReason `json:"reason" doc:"exists: a file was there and it wasn't to be overwritten."`
}

// MeetingBulkUploadResult is what a bulk upload did.
type MeetingBulkUploadResult struct {
	Meeting        string               `json:"meeting"        doc:"The meeting folder the files went into."`
	Uploaded       int                  `json:"uploaded"       doc:"How many files were stored."`
	Skipped        []string             `json:"skipped"        doc:"The paths that were to be skipped."`
	Failed         []MeetingBulkFailure `json:"failed"         doc:"Files that weren't stored, and why."`
	GroupsNotSaved bool                 `json:"groupsNotSaved" doc:"The files were stored, but their groups couldn't be."`
}

// BulkUploadFile is one file of a bulk upload, in request order.
type BulkUploadFile struct {
	Size int64
	UploadFile
}

// BulkUpload stores a chosen folder's files (paths[i] is files[i]'s path).
// A file that exists is only replaced if its path is in overwrite; one in
// skip isn't stored. Files in a subfolder get it as their group, saved to
// the meeting's sidecar once at the end. Needs the bucket's create policy.
func (s *Service) BulkUpload(
	ctx context.Context,
	uploadType string,
	year int,
	paths []string,
	files []BulkUploadFile,
	overwrite, skip []string,
) (*MeetingBulkUploadResult, error) {
	if len(paths) != len(files) {
		return nil, invalidf("%d paths for %d files", len(paths), len(files))
	}
	plan, err := s.planBulk(uploadType, year, paths)
	if err != nil {
		return nil, err
	}
	if err := auth.Require(ctx, plan.createPolicy); err != nil {
		return nil, err
	}
	var total int64
	for _, t := range plan.targets {
		total += files[t.index].Size
	}
	if total > MaxBulkBytes {
		return nil, errBulkTooLarge
	}
	toOverwrite := make(map[string]bool, len(overwrite))
	for _, p := range overwrite {
		toOverwrite[p] = true
	}
	toSkip := make(map[string]bool, len(skip))
	for _, p := range skip {
		toSkip[p] = true
	}

	result := &MeetingBulkUploadResult{
		Meeting: plan.meeting, Skipped: []string{}, Failed: []MeetingBulkFailure{},
	}
	groups := map[string]string{}
	for _, target := range plan.targets {
		if toSkip[target.relativePath] {
			result.Skipped = append(result.Skipped, target.relativePath)
			continue
		}
		fail := func(reason BulkFailureReason) {
			result.Failed = append(
				result.Failed,
				MeetingBulkFailure{Path: target.relativePath, Reason: reason},
			)
		}
		if !toOverwrite[target.relativePath] {
			// Checked and then written, not atomically: a file created in
			// between is overwritten.
			exists, err := s.store.Exists(ctx, plan.bucket, target.key)
			if err != nil {
				slog.ErrorContext(
					ctx,
					"documents: bulk upload check",
					"key",
					target.key,
					"err",
					err,
				)
				fail(BulkFailureError)
				continue
			}
			if exists {
				fail(BulkFailureExists)
				continue
			}
		}
		file := files[target.index]
		if _, err := s.store.Put(ctx, plan.bucket, target.key, file.Data, file.Size); err != nil {
			slog.ErrorContext(ctx, "documents: bulk upload", "key", target.key, "err", err)
			fail(BulkFailureError)
			continue
		}
		result.Uploaded++
		if target.group != "" {
			groups[meetingFileKey(target.key, plan.folder)] = target.group
		}
	}
	if len(groups) > 0 {
		err := s.updateGroupMap(ctx, plan.bucket, plan.folder, func(m groupMap) bool {
			for k, g := range groups {
				m[k] = g
			}
			return true
		})
		if err != nil {
			slog.ErrorContext(
				ctx,
				"documents: save bulk upload groups",
				"folder",
				plan.folder,
				"err",
				err,
			)
			result.GroupsNotSaved = true
		}
	}
	return result, nil
}
