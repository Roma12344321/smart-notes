package centrifugo

import "uuid"

const (
	graphNamespace         = "graph"
	notificationsNamespace = "notifications"
)

type Notification struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

func GraphChannel(userID uuid.UUID) string {
	return graphNamespace + ":" + userID.String()
}

func NotificationsChannel(userID uuid.UUID) string {
	return notificationsNamespace + ":" + userID.String()
}
