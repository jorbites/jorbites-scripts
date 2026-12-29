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
	t.Run("Generates personalized voting links excluding own recipes from list ID", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Pizza Contest",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "recipe1", Title: "Margherita", AuthorID: "authorA"},
				{ID: "recipe2", Title: "Pepperoni", AuthorID: "authorB"},
				{ID: "recipe3", Title: "Diavola", AuthorID: "authorA"},
				{ID: "recipe4", Title: "Quattro Formaggi", AuthorID: "authorC"},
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
		// authorA votes on recipe2, recipe4 (2 links)
		// authorB votes on recipe1, recipe3, recipe4 (3 links)
		// authorC votes on recipe1, recipe2, recipe3 (3 links)
		require.Len(t, lines, 8)

		expectedPairs := []struct {
			recipeID string
			authorID string
			voterID  string
		}{
			{"recipe2", "authorB", "authorA"},
			{"recipe4", "authorC", "authorA"},
			{"recipe1", "authorA", "authorB"},
			{"recipe3", "authorA", "authorB"},
			{"recipe4", "authorC", "authorB"},
			{"recipe1", "authorA", "authorC"},
			{"recipe2", "authorB", "authorC"},
			{"recipe3", "authorA", "authorC"},
		}

		for i, exp := range expectedPairs {
			parsed, parseErr := url.Parse(lines[i])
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
				{ID: "r1", Title: "Shoyu", AuthorID: "u1"},
				{ID: "r2", Title: "Tonkotsu", AuthorID: "u2"},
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
		require.Len(t, lines, 1)

		expected := defaultContestFormURL +
			"?usp=pp_url" +
			"&entry.342170842=" + url.QueryEscape("https://jorbites.com/recipes/r2") +
			"&entry.767643834=u2" +
			"&entry.245926083=" + url.QueryEscape("https://jorbites.com/profile/u1")
		assert.Equal(t, expected, lines[0])

		mockDB.AssertExpectations(t)
	})

	t.Run("External voter receives links for all recipes in the list", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Judge List",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Dish 1", AuthorID: "u1"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u2"},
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
		RootCmd.SetArgs([]string{"contest-forms", "list123", "--voter", "judge99"})

		err := RootCmd.Execute()
		require.NoError(t, err)

		lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
		require.Len(t, lines, 2)
		assert.Contains(t, lines[0], "entry.342170842="+url.QueryEscape("https://jorbites.com/recipes/r1"))
		assert.Contains(t, lines[0], "entry.245926083="+url.QueryEscape("https://jorbites.com/profile/judge99"))
		assert.Contains(t, lines[1], "entry.342170842="+url.QueryEscape("https://jorbites.com/recipes/r2"))
		assert.Contains(t, lines[1], "entry.245926083="+url.QueryEscape("https://jorbites.com/profile/judge99"))

		mockDB.AssertExpectations(t)
	})

	t.Run("Custom --form-url override", func(t *testing.T) {
		mockDB := new(MockDBClient)
		mockDB.On("GetPublicList", mock.Anything, "list123").Return(&db.PublicList{
			ID:        "list123",
			Name:      "Custom Form Contest",
			IsPrivate: false,
			Recipes: []db.ContestRecipe{
				{ID: "r1", Title: "Dish 1", AuthorID: "u1"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u2"},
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

		line := strings.TrimSpace(buf.String())
		assert.True(t, strings.HasPrefix(line, "https://docs.google.com/forms/d/e/custom-form/viewform?usp=pp_url&"))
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
				{ID: "r1", Title: "Dish 1", AuthorID: "u1"},
				{ID: "r2", Title: "Dish 2", AuthorID: "u1"},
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
