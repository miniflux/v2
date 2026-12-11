// SPDX-FileCopyrightText: Copyright The Miniflux Authors. All rights reserved.
// SPDX-License-Identifier: Apache-2.0

package matrixbot // import "miniflux.app/v2/internal/integration/matrixbot"

import (
	"fmt"
	"html"
	"log/slog"
	"strings"

	"miniflux.app/v2/internal/model"
)

// PushEntries pushes entries to matrix chat using integration settings provided
func PushEntries(feed *model.Feed, entries model.Entries, matrixBaseURL, matrixUsername, matrixPassword, matrixRoomID string) error {
	client := NewClient(matrixBaseURL)
	discovery, err := client.DiscoverEndpoints()
	if err != nil {
		return err
	}

	loginResponse, err := client.Login(discovery.HomeServerInformation.BaseURL, matrixUsername, matrixPassword)
	if err != nil {
		return err
	}

	// Each login creates a new device on the homeserver, so log out to remove it.
	defer func() {
		if err := client.Logout(discovery.HomeServerInformation.BaseURL, loginResponse.AccessToken); err != nil {
			slog.Warn("Unable to log out from Matrix", slog.Any("error", err))
		}
	}()

	textMessage, formattedMessage := formatMessages(feed, entries)

	_, err = client.SendFormattedTextMessage(
		discovery.HomeServerInformation.BaseURL,
		loginResponse.AccessToken,
		matrixRoomID,
		textMessage,
		formattedMessage,
	)

	return err
}

// formatMessages returns the plain text and HTML bodies of the message for the given entries.
func formatMessages(feed *model.Feed, entries model.Entries) (textMessage, formattedMessage string) {
	textMessages := make([]string, 0, len(entries))
	formattedTextMessages := make([]string, 0, len(entries))

	for _, entry := range entries {
		textMessages = append(textMessages, fmt.Sprintf(`[%s] %s - %s`, feed.Title, entry.Title, entry.URL))
		formattedTextMessages = append(formattedTextMessages, fmt.Sprintf(
			`<li><strong>%s</strong>: <a href="%s">%s</a></li>`,
			html.EscapeString(feed.Title),
			html.EscapeString(entry.URL),
			html.EscapeString(entry.Title),
		))
	}

	return strings.Join(textMessages, "\n"), "<ul>" + strings.Join(formattedTextMessages, "\n") + "</ul>"
}
