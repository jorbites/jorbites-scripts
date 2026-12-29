package cmd

import (
	"bytes"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/jorbites/jorbites-scripts/pkg/db"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func resetContestFormsFlags() {
	contestListFlag = ""
	contestVoterFlag = ""
	contestFormURLFlag = defaultContestFormURL
}

func TestExtractPathSegmentID(t *testing.T) {
	tests := []struct {
		name      string
		raw       string
		segment   string
		expected  string
		expectErr bool
	}{
		{
			name:     "Raw ID",
			raw:      "669b7be8f163ac944bc8a16e",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Full HTTPS list URL",
			raw:      "https://jorbites.com/lists/669b7be8f163ac944bc8a16e",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Full URL with trailing slash and query params",
			raw:      "https://jorbites.com/lists/669b7be8f163ac944bc8a16e/?utm_source=test#top",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Host without scheme",
			raw:      "jorbites.com/lists/669b7be8f163ac944bc8a16e",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Leading slash relative path",
			raw:      "/lists/669b7be8f163ac944bc8a16e",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Relative path without leading slash",
			raw:      "lists/669b7be8f163ac944bc8a16e",
			segment:  "lists",
			expected: "669b7be8f163ac944bc8a16e",
		},
		{
			name:     "Profile URL for voter",
			raw:      "https://jorbites.com/profile/user456",
			segment:  "profile",
			expected: "user456",
		},
		{
			name:      "Wrong path segment",
			raw:       "https://jorbites.com/recipes/669b7be8f163ac944bc8a16e",
			segment:   "lists",
			expectErr: true,
		},
		{
			name:      "Missing ID after segment",
			raw:       "https://jorbites.com/lists/",
			segment:   "lists",
			expectErr: true,
		},
		{
			name:      "Empty string",
			raw:       "   ",
			segment:   "lists",
			expectErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := extractPathSegmentID(tc.raw, tc.segment)
			if tc.expectErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.expected, got)
		})
	}
}

func TestContestFormsCommand(t *testing.T) {
	t.Run("Generates personalized voting links grouped by username excluding own recipes", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Pizza Contest",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "recipe1", Title: "Margherita", AuthorID: "authorA", AuthorName: "Alice"},
				{ID: "recipe2", Title: "Pepperoni", AuthorID: "authorB", AuthorName: "Bob"},
				{ID: "recipe3", Title: "Diavola", AuthorID: "authorA", AuthorName: "Alice"},
				{ID: "recipe4", Title: "Quattro Formaggi", AuthorID: "authorC", AuthorName: ""},
			},
		}, nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		SetAppURL("https://jorbites.com/")
		defer SetAppURL("http://localhost:3000")
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"contest-forms", "list123"})

		err := RootCmd.Execute()
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		// Alice: (2 links) -> 3 lines
		// Bob: (3 links) -> 4 lines
		// authorC: (3 links, falls back to ID when AuthorName is empty) -> 4 lines
		require.Len(t, lines, 11)

		assert.Equal(t, "Alice:", lines[0])
		assert.Equal(t, "Bob:", lines[3])
		assert.Equal(t, "authorC:", lines[7])

		expectedLinks := []struct {
			lineIdx     int
			recipeTitle string
			recipeID    string
			authorID    string
			voterID     string
		}{
			{1, "Pepperoni", "recipe2", "authorB", "authorA"},
			{2, "Quattro Formaggi", "recipe4", "authorC", "authorA"},
			{4, "Margherita", "recipe1", "authorA", "authorB"},
			{5, "Diavola", "recipe3", "authorA", "authorB"},
			{6, "Quattro Formaggi", "recipe4", "authorC", "authorB"},
			{8, "Margherita", "recipe1", "authorA", "authorC"},
			{9, "Pepperoni", "recipe2", "authorB", "authorC"},
			{10, "Diavola", "recipe3", "authorA", "authorC"},
		}

		for _, exp := range expectedLinks {
			expectedPrefix := "- " + exp.recipeTitle + ": "
			require.True(t, strings.HasPrefix(lines[exp.lineIdx], expectedPrefix), "expected prefix %q on line %d: %q", expectedPrefix, exp.lineIdx, lines[exp.lineIdx])
			rawURL := strings.TrimPrefix(lines[exp.lineIdx], expectedPrefix)

			parsed, parseErr := url.Parse(rawURL)
			require.NoError(t, parseErr)
			assert.Equal(t, "https", parsed.Scheme)
			assert.Equal(t, "docs.google.com", parsed.Host)
			assert.Equal(t, "/forms/d/e/1FAIpQLScze8Mi_GjtY6vEMNdtIDEMGKH4SqS0rRmB3UKzwPXKvRjhZQ/viewform", parsed.Path)

			q := parsed.Query()
			assert.Equal(t, "pp_url", q.Get("usp"))
			assert.Equal(t, "https://jorbites.com/recipes/"+exp.recipeID, q.Get(contestFormEntryRecipe))
			assert.Equal(t, exp.authorID, q.Get(contestFormEntryAuthorID))
			assert.Equal(t, "https://jorbites.com/profile/"+exp.voterID, q.Get(contestFormEntryVoterURL))
		}

		mockDB.AssertExpectations(t)
	})

	t.Run("Accepts full public list URL via --list flag and --voter profile URL", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "669b7be8f163ac944bc8a16e").Return(&db.PublicList{
			ID:        "669b7be8f163ac944bc8a16e",
			Name:      "Ramen Contest",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Shoyu", AuthorID: "u1", AuthorName: "Jordi"},
				{ID: "r2", Title: "Tonkotsu", AuthorID: "u2", AuthorName: "Maria"},
			},
		}, nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		SetAppURL("https://jorbites.com")
		defer SetAppURL("http://localhost:3000")
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{
			"contest-forms",
			"--list", "https://jorbites.com/lists/669b7be8f163ac944bc8a16e",
			"--voter", "https://jorbites.com/profile/u1",
		})

		err := RootCmd.Execute()
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 2)
		assert.Equal(t, "Jordi:", lines[0])

		expected := "- Tonkotsu: " + defaultContestFormURL +
			"?usp=pp_url" +
			"&entry.342170842=" + url.QueryEscape("https://jorbites.com/recipes/r2") +
			"&entry.767643834=u2" +
			"&entry.245926083=" + url.QueryEscape("https://jorbites.com/profile/u1")
		assert.Equal(t, expected, lines[1])

		mockDB.AssertExpectations(t)
	})

	t.Run("External voter resolves username and receives links for all recipes", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Judge List",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Dish 1", AuthorID: "u1", AuthorName: "Alice"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u2", AuthorName: "Bob"},
			},
		}, nil)
		mockDB.On("GetUserBadges", mock.Anything, "judge99").Return([]string{}, "Chef Judge", "judge@example.com", nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		SetAppURL("https://jorbites.com")
		defer SetAppURL("http://localhost:3000")
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{"contest-forms", "list123", "--voter", "judge99"})

		err := RootCmd.Execute()
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 3)
		assert.Equal(t, "Chef Judge:", lines[0])
		assert.True(t, strings.HasPrefix(lines[1], "- Dish 1: "))
		assert.Contains(t, lines[1], "entry.342170842="+url.QueryEscape("https://jorbites.com/recipes/r1"))
		assert.Contains(t, lines[1], "entry.245926083="+url.QueryEscape("https://jorbites.com/profile/judge99"))
		assert.True(t, strings.HasPrefix(lines[2], "- Dish 2: "))
		assert.Contains(t, lines[2], "entry.342170842="+url.QueryEscape("https://jorbites.com/recipes/r2"))
		assert.Contains(t, lines[2], "entry.245926083="+url.QueryEscape("https://jorbites.com/profile/judge99"))

		mockDB.AssertExpectations(t)
	})

	t.Run("Custom --form-url override", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Custom Form Contest",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Dish 1", AuthorID: "u1", AuthorName: "Alice"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u2", AuthorName: "Bob"},
			},
		}, nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		SetAppURL("https://jorbites.com")
		defer SetAppURL("http://localhost:3000")
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		buf := new(bytes.Buffer)
		RootCmd.SetOut(buf)
		RootCmd.SetArgs([]string{
			"contest-forms",
			"list123",
			"--voter", "u1",
			"--form-url", "https://docs.google.com/forms/d/e/custom-form/viewform",
		})

		err := RootCmd.Execute()
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 2)
		assert.Equal(t, "Alice:", lines[0])
		assert.True(t, strings.HasPrefix(lines[1], "- Dish 2: https://docs.google.com/forms/d/e/custom-form/viewform?usp=pp_url&"))
		mockDB.AssertExpectations(t)
	})

	t.Run("Errors when list is private", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "private123").Return(nil, errors.New("list 'private123' is private; only public lists can be used for contest voting"))

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		RootCmd.SetArgs([]string{"contest-forms", "private123"})
		err := RootCmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "is private")
		mockDB.AssertExpectations(t)
	})

	t.Run("Errors when list is empty", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "empty123").Return(&db.PublicList{
			ID:        "empty123",
			Name:      "Empty List",
			IsPrivate: false,
			Recipes:   []db.ContestRecipe{},
		}, nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		RootCmd.SetArgs([]string{"contest-forms", "empty123"})
		err := RootCmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "contains no recipes")
		mockDB.AssertExpectations(t)
	})

	t.Run("Errors when list has only one participant", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "solo123").Return(&db.PublicList{
			ID:        "solo123",
			Name:      "Solo List",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Dish 1", AuthorID: "u1", AuthorName: "Alice"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u1", AuthorName: "Alice"},
			},
		}, nil)

		SetDBClient(mockDB)
		defer SetDBClient(nil)
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		RootCmd.SetArgs([]string{"contest-forms", "solo123"})
		err := RootCmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "at least 2 different participants")
		mockDB.AssertExpectations(t)
	})

	t.Run("Errors when list argument is missing", func(t *testing.T) {
		mockDB := new(MockDBClient)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		RootCmd.SetArgs([]string{"contest-forms"})
		err := RootCmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing list ID or URL")
	})

	t.Run("Errors on invalid list URL", func(t *testing.T) {
		mockDB := new(MockDBClient)
		SetDBClient(mockDB)
		defer SetDBClient(nil)
		resetContestFormsFlags()
		defer resetContestFormsFlags()

		RootCmd.SetArgs([]string{"contest-forms", "https://jorbites.com/recipes/123"})
		err := RootCmd.Execute()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid list identifier")
	})
}
