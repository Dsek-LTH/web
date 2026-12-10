package notifications

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/dsek-lth/web/apps/api/internal/dbutil"
	"github.com/dsek-lth/web/apps/api/internal/integrations"
)

// nollningTagPrefix marks nollning tags: articles with one aren't posted
// to Discord.
const nollningTagPrefix = "[NOLLNING]"

// RealWebhooker implements integrations.Webhooker, posting new articles to
// Discord. The webhook URL and tags are the admin_settings keys
// "discord_webhook_se"/"webhook_tags_se", so admins can change them
// without a deploy.
type RealWebhooker struct {
	service *Service
}

func NewRealWebhooker(service *Service) *RealWebhooker {
	return &RealWebhooker{service: service}
}

var _ integrations.Webhooker = (*RealWebhooker)(nil)

type discordPayload struct {
	Content *string        `json:"content"`
	Embeds  []discordEmbed `json:"embeds"`
}

type discordEmbed struct {
	Title       string        `json:"title"`
	Author      discordAuthor `json:"author"`
	URL         string        `json:"url"`
	Description string        `json:"description"`
	Color       *int          `json:"color,omitempty"`
	Footer      discordFooter `json:"footer"`
	Timestamp   string        `json:"timestamp"`
}

type discordAuthor struct {
	Name    string  `json:"name"`
	IconURL *string `json:"icon_url,omitempty"`
}

type discordFooter struct {
	Text string `json:"text"`
}

func (w *RealWebhooker) NotifyNewArticle(
	ctx context.Context,
	article integrations.ArticleNotification,
) error {
	if article.Nollning {
		return nil
	}
	var tags []struct {
		ID     string
		NameSv string
		NameEn *string
		Color  *string
	}
	if len(article.TagIDs) > 0 {
		tagUUIDs, err := dbutil.ParseUUIDs(article.TagIDs)
		if err != nil {
			return invalidf("invalid tag id: %v", err)
		}
		rows, err := w.service.queries.ListTagsByIDs(ctx, tagUUIDs)
		if err != nil {
			return fmt.Errorf("list tags: %w", err)
		}
		for _, r := range rows {
			tags = append(tags, struct {
				ID     string
				NameSv string
				NameEn *string
				Color  *string
			}{
				ID: dbutil.UUIDStr(r.ID), NameSv: r.NameSv,
				NameEn: dbutil.TextPtr(r.NameEn), Color: dbutil.TextPtr(r.Color),
			})
		}
	}
	for _, t := range tags {
		if strings.HasPrefix(t.NameSv, nollningTagPrefix) {
			return nil
		}
	}

	settingRows, err := w.service.queries.GetAdminSettings(
		ctx,
		[]string{"discord_webhook_se", "webhook_tags_se"},
	)
	if err != nil {
		return fmt.Errorf("get admin settings: %w", err)
	}
	settings := make(map[string]string, len(settingRows))
	for _, r := range settingRows {
		if r.Value.Valid {
			settings[r.Key] = r.Value.String
		}
	}
	webhookURL := settings["discord_webhook_se"]
	if webhookURL == "" {
		return nil
	}
	if tagFilter, ok := settings["webhook_tags_se"]; ok && tagFilter != "" {
		allowed := make(map[string]bool)
		for _, id := range strings.Split(tagFilter, ",") {
			allowed[id] = true
		}
		matched := false
		for _, id := range article.TagIDs {
			if allowed[id] {
				matched = true
				break
			}
		}
		if !matched {
			return nil
		}
	}

	var color *int
	var footer string
	if len(article.TagIDs) > 0 {
		firstTagID := article.TagIDs[0]
		for _, t := range tags {
			if t.ID != firstTagID {
				continue
			}
			footer = t.NameSv
			if t.Color != nil {
				// Discord embed colors are 24-bit RGB.
				if c, err := strconv.ParseUint(
					strings.TrimPrefix(*t.Color, "#"),
					16,
					24,
				); err == nil {
					ci := int(c)
					color = &ci
				}
			}
		}
	}

	authorName, iconURL := "", (*string)(nil)
	if article.AuthorID != "" {
		authorUUID, err := dbutil.ParseUUID(article.AuthorID)
		if err == nil {
			row, err := w.service.queries.GetAuthorForNotification(ctx, authorUUID)
			if err == nil {
				first, last := "", ""
				if row.FirstName.Valid {
					first = row.FirstName.String
				}
				if row.LastName.Valid {
					last = row.LastName.String
				}
				authorName = strings.TrimSpace(fmt.Sprintf("%s %s", first, last))
				if row.PositionNameSv.Valid {
					authorName = fmt.Sprintf("%s | %s", authorName, row.PositionNameSv.String)
				}
				iconURL = dbutil.TextPtr(row.PicturePath)
			}
		}
	}

	var content *string
	if article.NotificationText != "" {
		content = &article.NotificationText
	}

	origin := getOriginOrDefault()
	payload := discordPayload{
		Content: content,
		Embeds: []discordEmbed{{
			Title:       article.HeaderSv,
			Author:      discordAuthor{Name: authorName, IconURL: iconURL},
			URL:         fmt.Sprintf("%s/news/%s", origin, article.Slug),
			Description: limitDescription(article.BodySv),
			Color:       color,
			Footer:      discordFooter{Text: footer},
			Timestamp:   time.Now().UTC().Format(time.RFC3339),
		}},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal discord payload: %w", err)
	}

	// An article may be announced more than once (a retried or late
	// scheduled send, an early publish). Only whoever claims it here posts,
	// so it never shows up twice on Discord.
	articleID, err := dbutil.ParseUUID(article.ArticleID)
	if err != nil {
		return invalidf("invalid article id: %v", err)
	}
	claimed, err := w.service.queries.ClaimArticleDiscordAnnouncement(ctx, articleID)
	if err != nil {
		return fmt.Errorf("claim discord announcement: %w", err)
	}
	if claimed == 0 {
		return nil
	}

	if err := postDiscordWebhook(ctx, webhookURL, body); err != nil {
		// Give the claim back so a retry can post it.
		if releaseErr := w.service.queries.ReleaseArticleDiscordAnnouncement(
			context.WithoutCancel(ctx),
			articleID,
		); releaseErr != nil {
			slog.Error(
				"notifications: release Discord claim",
				"slug",
				article.Slug,
				"err",
				releaseErr,
			)
		}
		return err
	}
	return nil
}

func postDiscordWebhook(ctx context.Context, webhookURL string, body []byte) error {
	client := &http.Client{Timeout: 10 * time.Second}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		webhookURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("build discord request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("discord webhook request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("discord webhook responded with %d", response.StatusCode)
	}
	return nil
}

// limitDescription flattens text to one line and cuts it to 256
// characters for the embed.
func limitDescription(text string) string {
	return truncate(strings.ReplaceAll(text, "\n", " "), 256)
}

// getOriginOrDefault is the site's origin for links (ORIGIN), or the local
// dev server's.
func getOriginOrDefault() string {
	if origin := os.Getenv("ORIGIN"); origin != "" {
		return origin
	}
	return "http://localhost:5173"
}
