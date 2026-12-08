package notifications

import (
	"fmt"
	"sort"
)

// rawNotification is one row from the notifications table plus its
// resolved sender: the input to groupNotifications.
type rawNotification struct {
	NotificationGroup
	fromAuthor *NotificationAuthor
}

// groupAuthorNames is the "John Smith, Jane Doe och 3 andra" text for a
// merged group.
func groupAuthorNames(authors []NotificationAuthor) string {
	count := len(authors)
	if count == 0 {
		return "Någon"
	}
	first := authors[0].Name
	if count == 1 {
		return first
	}
	if count == 2 {
		return fmt.Sprintf("%s och %s", first, authors[1].Name)
	}
	if count > 3 {
		return fmt.Sprintf("%s, %s och %d andra", first, authors[1].Name, count-2)
	}
	// exactly 3
	return fmt.Sprintf("%s, %s och %s", first, authors[1].Name, authors[2].Name)
}

// getGroupTexts writes a merged group's title and message. It's only
// called for types where shouldMergeNotifications is true (see
// mergeNotifications below), and handles each of them.
func getGroupTexts(group NotificationGroup) (title, message string) {
	names := groupAuthorNames(group.Authors)
	switch NotificationType(group.Type) {
	case TypeNewsLike:
		return group.Title, fmt.Sprintf("%s har gillat din nyhet", names)
	case TypeEventLike:
		return group.Title, fmt.Sprintf("%s har gillat ditt evenemang", names)
	case TypeMention:
		return fmt.Sprintf("%s har nämnt dig i kommentarer", names), group.Message
	case TypeEventGoing:
		return group.Title, fmt.Sprintf("%s kommer", names)
	case TypeEventInterested:
		return group.Title, fmt.Sprintf("%s är intresserade", names)
	case TypePing:
		return group.Title, fmt.Sprintf("%s har pingat dig", names)
	default:
		// Unreachable: mergeNotifications only calls this for the types
		// handled above.
		return group.Title, group.Message
	}
}

func mergeGroup(notifications []rawNotification) NotificationGroup {
	most := notifications[0]
	seen := make(map[string]bool)
	var authors []NotificationAuthor
	for _, n := range notifications {
		if n.fromAuthor == nil || seen[n.fromAuthor.ID] {
			continue
		}
		seen[n.fromAuthor.ID] = true
		authors = append(authors, *n.fromAuthor)
	}
	readAt := most.ReadAt
	for _, n := range notifications {
		if n.ReadAt == nil {
			readAt = nil
			break
		}
	}
	individualIDs := make([]int32, len(notifications))
	for i, n := range notifications {
		individualIDs[i] = n.ID
	}
	group := NotificationGroup{
		ID:            most.ID,
		Title:         most.Title,
		Message:       most.Message,
		Type:          most.Type,
		Link:          most.Link,
		ReadAt:        readAt,
		CreatedAt:     most.CreatedAt,
		Authors:       authors,
		IndividualIDs: individualIDs,
	}
	if shouldMergeNotifications[NotificationType(group.Type)] && len(notifications) > 1 {
		group.Title, group.Message = getGroupTexts(group)
	}
	return group
}

func toGroup(raw rawNotification) NotificationGroup {
	var authors []NotificationAuthor
	if raw.fromAuthor != nil {
		authors = []NotificationAuthor{*raw.fromAuthor}
	}
	return NotificationGroup{
		ID:            raw.ID,
		Title:         raw.Title,
		Message:       raw.Message,
		Type:          raw.Type,
		Link:          raw.Link,
		ReadAt:        raw.ReadAt,
		CreatedAt:     raw.CreatedAt,
		Authors:       authors,
		IndividualIDs: []int32{raw.ID},
	}
}

// mergeNotifications turns a bucket of same-(type, link) notifications
// into one Group (if shouldMergeNotifications[type]) or one Group per
// notification.
func mergeNotifications(bucket []rawNotification) []NotificationGroup {
	if len(bucket) == 1 {
		return []NotificationGroup{toGroup(bucket[0])}
	}
	if !shouldMergeNotifications[NotificationType(bucket[0].Type)] {
		groups := make([]NotificationGroup, len(bucket))
		for i, n := range bucket {
			groups[i] = toGroup(n)
		}
		return groups
	}
	return []NotificationGroup{mergeGroup(bucket)}
}

// groupNotifications buckets notifications by (type, link), merges each
// bucket, then sorts the groups newest first again (bucketing loses the
// order).
func groupNotifications(notifications []rawNotification) []NotificationGroup {
	order := make([]string, 0)
	buckets := make(map[string][]rawNotification)
	for _, n := range notifications {
		key := string(n.Type) + ";" + n.Link
		if _, ok := buckets[key]; !ok {
			order = append(order, key)
		}
		buckets[key] = append(buckets[key], n)
	}
	var groups []NotificationGroup
	for _, key := range order {
		groups = append(groups, mergeNotifications(buckets[key])...)
	}
	sort.SliceStable(groups, func(i, j int) bool {
		return groups[i].CreatedAt.After(groups[j].CreatedAt)
	})
	return groups
}
