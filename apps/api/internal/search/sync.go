package search

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/apinames"
	"github.com/dsek-lth/web/apps/api/internal/auth"
	"github.com/dsek-lth/web/apps/api/internal/dbutil"
)

// batchSize is how many documents go to Meilisearch per request.
const batchSize = 1000

// pdfConcurrency is how many PDFs are fetched and converted at once.
const pdfConcurrency = 10

func (s *Service) httpClient() *http.Client {
	return &http.Client{Timeout: 2 * time.Minute}
}

// StartSync begins a full rebuild in the background, for an admin
// (core:admin).
func (s *Service) StartSync(ctx context.Context) error {
	if err := auth.Require(ctx, apinames.CoreAdmin); err != nil {
		return err
	}
	return s.StartSyncUnchecked(ctx)
}

// StartSyncUnchecked begins a full rebuild in the background without an
// authorization check - for the SYNC_PASSWORD-protected endpoint, whose
// caller has no session. Returns ErrSyncRunning if one is already going,
// on any replica: the rebuild holds an advisory lock while it runs.
func (s *Service) StartSyncUnchecked(ctx context.Context) error {
	if s.meili == nil {
		return ErrUnavailable
	}
	unlock, ok, err := dbutil.TryLock(ctx, s.pool, dbutil.LockSearchSync, "")
	if err != nil {
		return fmt.Errorf("search: start sync: %w", err)
	}
	if !ok {
		return ErrSyncRunning
	}
	go func() {
		defer unlock()
		if err := s.sync(context.Background()); err != nil {
			slog.Error("search: sync failed", "err", err)
		}
	}()
	return nil
}

// sync rebuilds every index from scratch, each in a copy that replaces
// it once full (see replaceIndex).
func (s *Service) sync(ctx context.Context) error {
	start := time.Now()
	slog.Info("search: syncing Meilisearch")
	for _, index := range Indexes {
		if err := s.meili.ensureIndex(ctx, index); err != nil {
			return fmt.Errorf("create index %s: %w", index, err)
		}
	}

	type loader struct {
		index string
		load  func(context.Context) ([]map[string]any, error)
	}
	loaders := []loader{
		{IndexMembers, s.loadMembers},
		{IndexSongs, s.loadSongs},
		{IndexArticles, s.loadArticles},
		{IndexEvents, s.loadEvents},
		{IndexPositions, s.loadPositions},
		{IndexCommittees, s.loadCommittees},
	}
	// The document indexes need poppler; if it's down they are left as
	// they were rather than emptied.
	if s.poppler.healthy(ctx) {
		loaders = append(loaders,
			loader{IndexGoverningDocuments, s.loadGoverningDocuments},
			loader{IndexMeetingDocuments, s.loadMeetingDocuments},
		)
	} else {
		slog.Warn("search: poppler is not reachable, skipping the document indexes")
	}

	for _, l := range loaders {
		docs, err := l.load(ctx)
		if err != nil {
			return fmt.Errorf("load %s: %w", l.index, err)
		}
		if err := s.replaceIndex(ctx, l.index, docs); err != nil {
			return fmt.Errorf("sync %s: %w", l.index, err)
		}
		slog.Info("search: synced", "index", l.index, "documents", len(docs))
	}
	slog.Info("search: sync done", "duration_ms", time.Since(start).Milliseconds())
	return nil
}

// rebuildSuffix names the copy of an index a sync fills before swapping
// it in.
const rebuildSuffix = "_rebuild"

// replaceIndex fills a fresh copy of the index with docs and swaps it in,
// so searches keep finding the old documents until the new ones are all
// there. If any step fails, the live index is left as it was.
func (s *Service) replaceIndex(ctx context.Context, index string, docs []map[string]any) error {
	rebuild := index + rebuildSuffix
	// A sync that failed part way can have left its copy behind.
	if err := s.meili.deleteIndex(ctx, rebuild); err != nil {
		return err
	}
	if err := s.meili.ensureIndex(ctx, rebuild); err != nil {
		return err
	}
	if err := s.meili.updateSettings(ctx, rebuild, indexDefs[index].settings); err != nil {
		return err
	}
	for i := 0; i < len(docs); i += batchSize {
		if err := s.meili.addDocuments(
			ctx,
			rebuild,
			docs[i:min(i+batchSize, len(docs))],
		); err != nil {
			return err
		}
	}
	if err := s.meili.swapIndexes(ctx, index, rebuild); err != nil {
		return err
	}
	// After the swap, the copy holds the old documents.
	return s.meili.deleteIndex(ctx, rebuild)
}

// The loaders below build each index's documents. The frontend's result
// components read these field names.

func (s *Service) loadMembers(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListMembersForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		docs = append(docs, map[string]any{
			"id":             meiliID(dbutil.UUIDStr(r.ID)),
			"studentId":      dbutil.TextPtr(r.StudentID),
			"firstName":      dbutil.TextPtr(r.FirstName),
			"lastName":       dbutil.TextPtr(r.LastName),
			"nickname":       dbutil.TextPtr(r.Nickname),
			"picturePath":    dbutil.TextPtr(r.PicturePath),
			"classYear":      dbutil.Int4Ptr(r.ClassYear),
			"classProgramme": dbutil.TextPtr(r.ClassProgramme),
			"fullName":       strings.TrimSpace(r.FirstName.String + " " + r.LastName.String),
		})
	}
	return docs, nil
}

func (s *Service) loadSongs(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListSongsForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		docs = append(docs, map[string]any{
			"id":       meiliID(dbutil.UUIDStr(r.ID)),
			"title":    r.Title,
			"category": dbutil.TextPtr(r.Category),
			"lyrics":   r.Lyrics,
			"melody":   dbutil.TextPtr(r.Melody),
			"slug":     r.Slug,
		})
	}
	return docs, nil
}

func (s *Service) loadArticles(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListArticlesForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		docs = append(docs, map[string]any{
			"id":          meiliID(dbutil.UUIDStr(row.ID)),
			"headerSv":    row.HeaderSv,
			"headerEn":    dbutil.TextPtr(row.HeaderEn),
			"bodySv":      row.BodySv,
			"bodyEn":      dbutil.TextPtr(row.BodyEn),
			"slug":        row.Slug,
			"publishedAt": dbutil.TimePtr(row.PublishedDatetime),
			"author": map[string]any{
				"firstName":   dbutil.TextPtr(row.AuthorFirstName),
				"lastName":    dbutil.TextPtr(row.AuthorLastName),
				"nickname":    dbutil.TextPtr(row.AuthorNickname),
				"picturePath": dbutil.TextPtr(row.AuthorPicturePath),
			},
		})
	}
	return docs, nil
}

func (s *Service) loadEvents(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListEventsForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		docs = append(docs, map[string]any{
			"id":            meiliID(dbutil.UUIDStr(r.ID)),
			"titleSv":       r.TitleSv,
			"titleEn":       dbutil.TextPtr(r.TitleEn),
			"descriptionSv": r.DescriptionSv,
			"descriptionEn": dbutil.TextPtr(r.DescriptionEn),
			"slug":          dbutil.TextPtr(r.Slug),
			"startDatetime": dbutil.TimePtr(r.StartDatetime),
			"endDatetime":   dbutil.TimePtr(r.EndDatetime),
			"location":      dbutil.TextPtr(r.Location),
		})
	}
	return docs, nil
}

func (s *Service) loadPositions(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListPositionsForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		var committee map[string]any
		if row.CommitteeID.Valid {
			committee = map[string]any{
				"id":            dbutil.UUIDStr(row.CommitteeID),
				"shortName":     dbutil.TextPtr(row.CommitteeShortName),
				"nameSv":        dbutil.TextPtr(row.CommitteeNameSv),
				"nameEn":        dbutil.TextPtr(row.CommitteeNameEn),
				"darkImageUrl":  dbutil.TextPtr(row.CommitteeDarkImageUrl),
				"lightImageUrl": dbutil.TextPtr(row.CommitteeLightImageUrl),
				"monoImageUrl":  dbutil.TextPtr(row.CommitteeMonoImageUrl),
			}
		}
		docs = append(docs, map[string]any{
			"id":              meiliID(row.ID),
			"dsekId":          row.ID,
			"nameSv":          row.NameSv,
			"nameEn":          dbutil.TextPtr(row.NameEn),
			"descriptionSv":   dbutil.TextPtr(row.DescriptionSv),
			"descriptionEn":   dbutil.TextPtr(row.DescriptionEn),
			"committeeId":     dbutil.UUIDStrPtr(row.CommitteeID),
			"committee":       committee,
			"committeeNameSv": row.CommitteeNameSv.String,
			"committeeNameEn": row.CommitteeNameEn.String,
		})
	}
	return docs, nil
}

func (s *Service) loadCommittees(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListCommitteesForSearch(ctx)
	if err != nil {
		return nil, err
	}
	docs := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		docs = append(docs, map[string]any{
			"id":            meiliID(dbutil.UUIDStr(r.ID)),
			"shortName":     dbutil.TextPtr(r.ShortName),
			"nameSv":        r.NameSv,
			"nameEn":        dbutil.TextPtr(r.NameEn),
			"descriptionSv": dbutil.TextPtr(r.DescriptionSv),
			"descriptionEn": dbutil.TextPtr(r.DescriptionEn),
			"darkImageUrl":  dbutil.TextPtr(r.DarkImageUrl),
			"lightImageUrl": dbutil.TextPtr(r.LightImageUrl),
			"monoImageUrl":  dbutil.TextPtr(r.MonoImageUrl),
		})
	}
	return docs, nil
}

func (s *Service) loadGoverningDocuments(ctx context.Context) ([]map[string]any, error) {
	rows, err := s.queries.ListGoverningDocumentsForSearch(ctx)
	if err != nil {
		return nil, err
	}
	client := s.httpClient()
	return extractAll(ctx, len(rows), func(i int) map[string]any {
		row := rows[i]
		pdf, err := fetchPDF(ctx, client, row.Url)
		if err != nil {
			slog.Warn("search: skipping governing document", "title", row.Title, "err", err)
			return nil
		}
		content, err := s.poppler.toText(ctx, pdf, row.Title)
		if err != nil {
			slog.Warn("search: skipping governing document", "title", row.Title, "err", err)
			return nil
		}
		return map[string]any{
			"id":      meiliID(dbutil.UUIDStr(row.ID)),
			"title":   row.Title,
			"type":    string(row.Type),
			"url":     row.Url,
			"content": content,
		}
	}), nil
}

// loadMeetingDocuments indexes every PDF (by its .pdf extension) in the
// documents bucket.
func (s *Service) loadMeetingDocuments(ctx context.Context) ([]map[string]any, error) {
	objects, err := s.store.List(ctx, s.documentBucket, "", true)
	if err != nil {
		return nil, err
	}
	var pdfs []int
	for i, object := range objects {
		if !object.IsDir && strings.EqualFold(path.Ext(object.Key), ".pdf") {
			pdfs = append(pdfs, i)
		}
	}
	return extractAll(ctx, len(pdfs), func(i int) map[string]any {
		object := objects[pdfs[i]]
		pdf, err := s.store.Get(ctx, s.documentBucket, object.Key)
		if err != nil {
			slog.Warn("search: skipping meeting document", "key", object.Key, "err", err)
			return nil
		}
		content, err := s.poppler.toText(ctx, pdf, object.Name)
		if err != nil {
			slog.Warn("search: skipping meeting document", "key", object.Key, "err", err)
			return nil
		}
		return map[string]any{
			"id":      meiliID(object.Key),
			"title":   object.Name,
			"url":     object.URL,
			"content": content,
		}
	}), nil
}

// extractAll runs build for 0..n-1, pdfConcurrency at a time, keeping
// input order and dropping nil results (skipped documents).
func extractAll(ctx context.Context, count int, build func(int) map[string]any) []map[string]any {
	results := make([]map[string]any, count)
	sem := make(chan struct{}, pdfConcurrency)
	var wg sync.WaitGroup
	for i := range count {
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = build(i)
		}()
	}
	wg.Wait()
	docs := make([]map[string]any, 0, count)
	for _, doc := range results {
		if doc != nil {
			docs = append(docs, doc)
		}
	}
	return docs
}
