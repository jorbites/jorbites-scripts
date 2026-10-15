package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

var (
	userIDFlag           string
	badgeFlag            string
	forceFlag            bool
	skipNotificationFlag bool
	readerScanner        *bufio.Scanner // helper for testing mock stdin
)

type NotificationPayload struct {
	Type      string            `json:"type"`
	Recipient string            `json:"recipient"`
	Metadata  map[string]string `json:"metadata"`
}

func sendBadgeNotification(notifierURL, notifierToken, userID, userEmail, badgeName string) error {
	if notifierURL == "" {
		return fmt.Errorf("notifier URL is empty")
	}
	if notifierToken == "" {
		return fmt.Errorf("notifier API key/token is empty")
	}

	cleanURL := strings.TrimSuffix(notifierURL, "/")
	if !strings.HasSuffix(cleanURL, "/notifications") {
		cleanURL += "/notifications"
	}

	payload := NotificationPayload{
		Type:      "NEW_BADGE",
		Recipient: userEmail,
		Metadata: map[string]string{
			"badgeName": badgeName,
			"userId":    userID,
		},
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal notification payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, cleanURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create notification request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", notifierToken)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send request to notifier: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("notifier responded with status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	return nil
}

func parseUserAndBadgeArgs(args []string) (string, string, error) {
	var userID, badgeName string

	if len(args) >= 2 {
		userID = args[0]
		badgeName = args[1]
	} else {
		userID = userIDFlag
		badgeName = badgeFlag
	}

	if userID == "" {
		return "", "", fmt.Errorf("missing user ID; specify it as a positional argument or use --user-id")
	}

	if badgeName == "" {
		return "", "", fmt.Errorf("missing badge name; specify it as a positional argument or use --badge")
	}

	return userID, badgeName, nil
}

func fetchAvailableBadges(baseAppURL string) ([]string, error) {
	client := &http.Client{Timeout: 8 * time.Second}
	url := fmt.Sprintf("%s/api/badges", strings.TrimSuffix(baseAppURL, "/"))

	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP status %d", resp.StatusCode)
	}

	var badges []string
	if err := json.NewDecoder(resp.Body).Decode(&badges); err != nil {
		return nil, err
	}

	return badges, nil
}

func askForConfirmation(prompt string) (bool, error) {
	_, _ = fmt.Fprint(RootCmd.OutOrStdout(), prompt)
	var text string

	if readerScanner != nil {
		// Used in unit tests
		if readerScanner.Scan() {
			text = readerScanner.Text()
		}
	} else {
		scanner := bufio.NewScanner(os.Stdin)
		if scanner.Scan() {
			text = scanner.Text()
		}
		if err := scanner.Err(); err != nil {
			return false, err
		}
	}

	text = strings.ToLower(strings.TrimSpace(text))
	return text == "y" || text == "yes", nil
}
