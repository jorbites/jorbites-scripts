package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestAssignBadgeCommand(t *testing.T) {
	t.Run("Already has badge", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{"week_streak"}, "John Doe", "john@example.com", nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		// Set flags/args
		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		SetNotifierURL("")
		SetNotifierToken("")
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "week_streak"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "already has the badge")
		mockDB.AssertExpectations(t)
	})
	t.Run("Success path with API validation and notifier not configured", func(t *testing.T) {
		// Start mock HTTP server for validation
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/badges", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]string{"week_streak", "level_100"})
		}))
		defer server.Close()
		SetAppURL(server.URL)
		defer SetAppURL("http://localhost:3000")
		SetNotifierURL("")
		SetNotifierToken("")
		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "week_streak").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "week_streak"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'week_streak' assigned to user 'John Doe'")
		assert.Contains(t, buf.String(), "Warning: Jorbites Notifier is not configured")
		mockDB.AssertExpectations(t)
	})
	t.Run("Success path with notifier integration sending email", func(t *testing.T) {
		badgeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, "/api/badges", r.URL.Path)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]string{"week_streak", "level_100"})
		}))
		defer badgeServer.Close()
		SetAppURL(badgeServer.URL)
		defer SetAppURL("http://localhost:3000")

		var receivedPayload NotificationPayload
		var receivedAPIKey string
		notifierServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/notifications", r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			receivedAPIKey = r.Header.Get("X-API-Key")
			_ = json.NewDecoder(r.Body).Decode(&receivedPayload)
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		}))
		defer notifierServer.Close()
		SetNotifierURL(notifierServer.URL)
		defer SetNotifierURL("")
		SetNotifierToken("secret-token")
		defer SetNotifierToken("")

		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "level_100").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)

		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "level_100"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'level_100' assigned to user 'John Doe'")
		assert.Contains(t, buf.String(), "Success: Sent badge notification to jorbites-notifier for user 'John Doe' (john@example.com).")
		assert.Equal(t, "secret-token", receivedAPIKey)
		assert.Equal(t, "NEW_BADGE", receivedPayload.Type)
		assert.Equal(t, "john@example.com", receivedPayload.Recipient)
		assert.Equal(t, "level_100", receivedPayload.Metadata["badgeName"])
		assert.Equal(t, "user123", receivedPayload.Metadata["userId"])
		mockDB.AssertExpectations(t)
	})
	t.Run("Notifier returns error response", func(t *testing.T) {
		badgeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode([]string{"level_100"})
		}))
		defer badgeServer.Close()
		SetAppURL(badgeServer.URL)
		defer SetAppURL("http://localhost:3000")

		notifierServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}))
		defer notifierServer.Close()
		SetNotifierURL(notifierServer.URL)
		defer SetNotifierURL("")
		SetNotifierToken("secret-token")
		defer SetNotifierToken("")

		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "level_100").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)

		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "level_100"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'level_100' assigned to user 'John Doe'")
		assert.Contains(t, buf.String(), "Warning: Failed to send notification to jorbites-notifier: notifier responded with status 500")
		mockDB.AssertExpectations(t)
	})
	t.Run("User has no email address", func(t *testing.T) {
		badgeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode([]string{"level_100"})
		}))
		defer badgeServer.Close()
		SetAppURL(badgeServer.URL)
		defer SetAppURL("http://localhost:3000")

		notifierServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("notifier should not be called when user has no email")
		}))
		defer notifierServer.Close()
		SetNotifierURL(notifierServer.URL)
		defer SetNotifierURL("")
		SetNotifierToken("secret-token")
		defer SetNotifierToken("")

		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "level_100").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)

		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "level_100"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'level_100' assigned to user 'John Doe'")
		assert.Contains(t, buf.String(), "Warning: User 'John Doe' (user123) has no email address; skipping notification.")
		mockDB.AssertExpectations(t)
	})
	t.Run("Skip notification flag passed", func(t *testing.T) {
		badgeServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode([]string{"level_100"})
		}))
		defer badgeServer.Close()
		SetAppURL(badgeServer.URL)
		defer SetAppURL("http://localhost:3000")

		notifierServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatal("notifier should not be called when --skip-notification is passed")
		}))
		defer notifierServer.Close()
		SetNotifierURL(notifierServer.URL)
		defer SetNotifierURL("")
		SetNotifierToken("secret-token")
		defer SetNotifierToken("")

		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "level_100").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)

		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "level_100", "--skip-notification"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'level_100' assigned to user 'John Doe'")
		assert.NotContains(t, buf.String(), "Sent badge notification")
		mockDB.AssertExpectations(t)
	})
	t.Run("API validation fails but user confirms", func(t *testing.T) {
		// Mock API returns other badges, not 'special_badge'
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]string{"week_streak"})
		}))
		defer server.Close()
		SetAppURL(server.URL)
		defer SetAppURL("http://localhost:3000")
		SetNotifierURL("")
		SetNotifierToken("")
		// Mock user inputs 'y'
		readerScanner = bufio.NewScanner(strings.NewReader("y\n"))
		defer func() { readerScanner = nil }()
		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		mockDB.On("AssignBadgeToUser", mock.Anything, "user123", "special_badge").Return(nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"assign-badge", "user123", "special_badge"})
		err := RootCmd.Execute()
		assert.NoError(t, err)
		assert.Contains(t, buf.String(), "Success: Badge 'special_badge' assigned to user 'John Doe'")
		mockDB.AssertExpectations(t)
	})
	t.Run("API validation fails and user aborts", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]string{"week_streak"})
		}))
		defer server.Close()
		SetAppURL(server.URL)
		defer SetAppURL("http://localhost:3000")
		SetNotifierURL("")
		SetNotifierToken("")
		// Mock user inputs 'n'
		readerScanner = bufio.NewScanner(strings.NewReader("n\n"))
		defer func() { readerScanner = nil }()
		mockDB := new(MockDBClient)
		mockDB.On("GetUserBadges", mock.Anything, "user123").Return([]string{}, "John Doe", "john@example.com", nil)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		userIDFlag = ""
		badgeFlag = ""
		forceFlag = false
		skipNotificationFlag = false
		RootCmd.SetArgs([]string{"assign-badge", "user123", "special_badge"})
		err := RootCmd.Execute()
		assert.Error(t, err)
		assert.Equal(t, "assignment aborted by user", err.Error())
	})
}
