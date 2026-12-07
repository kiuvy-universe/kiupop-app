package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const notificationInboxLimit = 50

type notificationInbox struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Items         []inboxNotification `json:"items"`
}

type inboxNotification struct {
	EventID    string    `json:"eventId"`
	Type       string    `json:"type"`
	TemplateID string    `json:"templateId"`
	CreatedAt  time.Time `json:"createdAt"`
}

func (h *Handler) notifications(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	items, err := h.svc.repo.inboxNotifications(r.Context(), r.PathValue("id"), user(r))
	h.reply(w, r, http.StatusOK, notificationInbox{SchemaVersion: 1, Items: items}, err)
}

// inboxNotifications reads only the milestone metadata. The owner check and
// event scan share one snapshot, including when the session has no milestones.
func (r *Repo) inboxNotifications(ctx context.Context, sessionID, userID string) ([]inboxNotification, error) {
	if !validUUID(sessionID) || userID == "" {
		return nil, ErrSessionNotFound
	}

	rows, err := r.pool.Query(ctx, `
		SELECT n.id, COALESCE(n.type, ''), COALESCE(n.created_at, 'epoch'::timestamptz)
		FROM agent_sessions s
		LEFT JOIN LATERAL (
			SELECT id, type, created_at
			FROM agent_events
			WHERE session_id = s.id AND type IN ('store.ready', 'store.published')
			ORDER BY id DESC
			LIMIT $3
		) n ON true
		WHERE s.id = $1 AND s.user_id = $2
		ORDER BY n.id DESC
	`, sessionID, userID, notificationInboxLimit)
	if err != nil {
		return nil, fmt.Errorf("query agent notification inbox: %w", err)
	}
	defer rows.Close()

	items := []inboxNotification{}
	foundSession := false
	for rows.Next() {
		foundSession = true
		var id *int64
		var kind string
		var createdAt time.Time
		if err := rows.Scan(&id, &kind, &createdAt); err != nil {
			return nil, fmt.Errorf("scan agent notification inbox: %w", err)
		}
		if id == nil {
			continue
		}
		digest := sha256.Sum256([]byte("kiupop:notification:" + strings.ToLower(sessionID) + ":" + strconv.FormatInt(*id, 10)))
		items = append(items, inboxNotification{
			EventID:    hex.EncodeToString(digest[:16]),
			Type:       kind,
			TemplateID: "kiupop." + kind,
			CreatedAt:  createdAt.UTC(),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read agent notification inbox: %w", err)
	}
	if !foundSession {
		return nil, ErrSessionNotFound
	}
	return items, nil
}
