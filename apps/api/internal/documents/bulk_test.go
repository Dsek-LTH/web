package documents

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/storage"
)

func bulkFiles(contents ...string) []BulkUploadFile {
	files := make([]BulkUploadFile, len(contents))
	for i, c := range contents {
		files[i] = BulkUploadFile{
			Size:       int64(len(c)),
			UploadFile: UploadFile{Filename: "f", Data: strings.NewReader(c)},
		}
	}
	return files
}

// How a bulk upload's paths are checked and placed.
func TestPlanBulkRejectsWhatMainRejects(t *testing.T) {
	service := newTestService(newMemStore())
	year := time.Now().Year()
	for name, paths := range map[string][]string{
		"no files":         {"S01/.DS_Store"},
		"two meetings":     {"S01/a.pdf", "S02/b.pdf"},
		"too deep":         {"S01/a/b/c.pdf"},
		"no folder":        {"a.pdf"},
		"traversal":        {"S01/../a.pdf"},
		"reserved group":   {"S01/_groups.json/a.pdf"},
		"duplicate key":    {"S01/a.pdf", "S01/a.pdf"},
		"absolute path":    {"/S01/a.pdf"},
		"backslashed path": {`S01\a.pdf`},
	} {
		if _, err := service.planBulk(
			UploadMeeting,
			year,
			paths,
		); !errors.Is(
			err,
			ErrInvalidInput,
		) {
			t.Errorf("%s: %v, want invalid input", name, err)
		}
	}
	if _, err := service.planBulk(
		UploadRequirement,
		year,
		[]string{"S01/a.pdf"},
	); !errors.Is(
		err,
		ErrInvalidInput,
	) {
		t.Errorf("requirement profiles: %v, want invalid input", err)
	}
}

func TestBulkUploadGroupsSubfoldersAndHonoursDecisions(t *testing.T) {
	store := newMemStore()
	service := newTestService(store)
	year := time.Now().Year()
	base := "public/" + strconv.Itoa(year) + "/S01/"
	store.put("documents", base+"Taken.pdf", "old")
	store.put("documents", base+"Kept.pdf", "old")

	paths := []string{
		"S01/Kallelse.pdf",
		"S01/Motion 1/Motion.pdf",
		"S01/Taken.pdf",
		"S01/Kept.pdf",
		"S01/Skipped.pdf",
		"S01/.DS_Store",
	}
	conflicts, err := service.BulkConflicts(asAdmin(), MeetingBulkConflictsInput{
		Type: UploadMeeting, Year: year, Paths: paths,
	})
	if err != nil {
		t.Fatal(err)
	}
	if conflicts.Meeting != "S01" ||
		!slices.Equal(conflicts.Conflicts, []string{"S01/Taken.pdf", "S01/Kept.pdf"}) {
		t.Fatalf("conflicts = %+v", conflicts)
	}

	if _, err := service.BulkConflicts(asAdmin(), MeetingBulkConflictsInput{
		Type:  UploadMeeting,
		Year:  year,
		Paths: []string{"S01/big.pdf"},
		Sizes: []int64{MaxBulkBytes + 1},
	}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("too large a folder: %v, want invalid input", err)
	}

	result, err := service.BulkUpload(asAdmin(), UploadMeeting, year, paths,
		bulkFiles("a", "b", "new", "new", "e", "junk"),
		[]string{"S01/Taken.pdf"}, []string{"S01/Skipped.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Uploaded != 3 || !slices.Equal(result.Skipped, []string{"S01/Skipped.pdf"}) ||
		len(
			result.Failed,
		) != 1 || result.Failed[0] != (MeetingBulkFailure{"S01/Kept.pdf", BulkFailureExists}) ||
		result.GroupsNotSaved {
		t.Fatalf("result = %+v", result)
	}
	for key, want := range map[string]string{
		base + "Kallelse.pdf":        "a",
		base + "Motion 1/Motion.pdf": "b",
		base + "Taken.pdf":           "new",
		base + "Kept.pdf":            "old",
	} {
		if got := string(store.objects["documents"][key].data); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if _, ok := store.objects["documents"][base+".DS_Store"]; ok {
		t.Error(".DS_Store was uploaded")
	}
	groups, err := service.loadGroupMap(asAdmin(), "documents", strings.TrimSuffix(base, "/"))
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups["Motion 1/Motion.pdf"] != "Motion 1" {
		t.Errorf("groups = %v", groups)
	}

	// Without the create policy nothing is stored.
	if _, err := service.BulkUpload(with(), UploadMeeting, year, []string{"S01/x.pdf"},
		bulkFiles("x"), nil, nil); err == nil {
		t.Error("upload without fileHandler:documents:create succeeded")
	}
}

// Requirement profiles are grouped by the folder below the year, and the
// upload form is offered every one-level folder.
func TestRequirementFolders(t *testing.T) {
	store := newMemStore()
	service := newTestService(store)
	for _, key := range []string{
		"public/kravprofiler/2025/cpu/a.pdf",
		"public/kravprofiler/2026/HTM1/b.pdf",
		"public/kravprofiler/2026/HTM1/sub/c.pdf",
		"public/kravprofiler/2026/loose.pdf",
	} {
		store.put("files", key, "x")
	}
	folders, err := service.ListRequirementFolders(asAdmin())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(folders, []string{"HTM1", "cpu"}) {
		t.Errorf("folders = %v, want [HTM1 cpu]", folders)
	}
	listed, err := service.ListRequirements(asAdmin(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range listed {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"", "HTM1", "HTM1/sub"}) {
		t.Errorf("2026's folders = %q", names)
	}
}

// newTestService is a Service without a database: sidecar updates skip
// the advisory lock, which tests running one update at a time don't need.
func newTestService(store storage.Backend) *Service {
	service := NewService(nil, store, "documents", "files")
	service.lockFolder = func(_ context.Context, _ string, fn func() error) error { return fn() }
	return service
}
