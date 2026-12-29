package cmd

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jorbites/jorbites-scripts/pkg/db"
	"github.com/spf13/cobra"
)

const (
	defaultContestFormURL    = "https://docs.google.com/forms/d/e/1FAIpQLScze8Mi_GjtY6vEMNdtIDEMGKH4SqS0rRmB3UKzwPXKvRjhZQ/viewform"
	contestFormEntryRecipe   = "entry.342170842"
	contestFormEntryAuthorID = "entry.767643834"
	contestFormEntryVoterURL = "entry.245926083"
)

var (
	contestListFlag    string
	contestVoterFlag   string
	contestFormURLFlag string
)

func init() {
	contestFormsCmd.Flags().StringVar(&contestListFlag, "list", "", "Public Jorbites list ID or URL")
	contestFormsCmd.Flags().StringVar(&contestVoterFlag, "voter", "", "Filter links to a specific voter user ID or profile URL")
	contestFormsCmd.Flags().StringVar(&contestFormURLFlag, "form-url", defaultContestFormURL, "Google Form base URL")
	RootCmd.AddCommand(contestFormsCmd)
}

var contestFormsCmd = &cobra.Command{
	Use:     "contest-forms [listID-or-URL]",
	Aliases: []string{"create-contest-forms", "generate-contest-forms"},
	Short:   "Generate Google Form voting links for a Jorbites contest list",
	Long: `Queries a public Jorbites list from MongoDB and prints prefilled Google Form voting links grouped by participant username.

For each participant who authored a recipe in the list, links are generated for every other participant's recipe (excluding their own).
Pass --voter to generate links for a single user ID or profile URL.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		rawList := contestListFlag
		if len(args) > 0 {
			rawList = args[0]
		}
		if strings.TrimSpace(rawList) == "" {
			return fmt.Errorf("missing list ID or URL; specify it as a positional argument or use --list")
		}

		listID, err := extractPathSegmentID(rawList, "lists")
		if err != nil {
			return fmt.Errorf("invalid list identifier: %w", err)
		}

		var voterFilter string
		if strings.TrimSpace(contestVoterFlag) != "" {
			voterFilter, err = extractPathSegmentID(contestVoterFlag, "profile")
			if err != nil {
				return fmt.Errorf("invalid voter identifier: %w", err)
			}
		}

		if dbClient == nil {
			return fmt.Errorf("database URL is not configured; set DATABASE_URL or MONGO_URI, or pass --db-url")
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		publicList, err := dbClient.GetPublicList(ctx, listID)
		if err != nil {
			return err
		}

		var voterFilterName string
		if voterFilter != "" {
			foundInList := false
			for _, recipe := range publicList.Recipes {
				if recipe.AuthorID == voterFilter {
					voterFilterName = recipe.AuthorName
					foundInList = true
					break
				}
			}
			if !foundInList {
				if _, userName, _, lookupErr := dbClient.GetUserBadges(ctx, voterFilter); lookupErr == nil && userName != "" && userName != "Unnamed User" {
					voterFilterName = userName
				}
			}
		}

		formURL := strings.TrimSpace(contestFormURLFlag)
		if formURL == "" {
			formURL = defaultContestFormURL
		}

		groups, err := generateContestFormGroups(appURL, formURL, publicList.Recipes, voterFilter, voterFilterName)
		if err != nil {
			return err
		}

		for _, group := range groups {
			cmd.Printf("%s:\n", group.VoterName)
			for _, link := range group.Links {
				cmd.Printf("- %s: %s\n", link.RecipeTitle, link.URL)
			}
		}

		return nil
	},
}

func extractPathSegmentID(raw, expectedSegment string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("value cannot be empty")
	}

	if !strings.Contains(trimmed, "://") && !strings.Contains(trimmed, "/") {
		return trimmed, nil
	}

	parseTarget := trimmed
	if !strings.Contains(parseTarget, "://") {
		if strings.HasPrefix(parseTarget, "/") {
			parseTarget = "https://example.invalid" + parseTarget
		} else if strings.HasPrefix(parseTarget, expectedSegment+"/") {
			parseTarget = "https://example.invalid/" + parseTarget
		} else {
			parseTarget = "https://" + parseTarget
		}
	}

	parsed, err := url.Parse(parseTarget)
	if err != nil {
		return "", fmt.Errorf("failed to parse URL '%s': %w", trimmed, err)
	}

	cleanPath := strings.Trim(parsed.Path, "/")
	if cleanPath == "" {
		return "", fmt.Errorf("URL '%s' does not contain '/%s/<id>'", trimmed, expectedSegment)
	}

	segments := strings.Split(cleanPath, "/")
	if len(segments) < 2 || segments[len(segments)-2] != expectedSegment || segments[len(segments)-1] == "" {
		return "", fmt.Errorf("URL '%s' must end with '/%s/<id>'", trimmed, expectedSegment)
	}

	return segments[len(segments)-1], nil
}

type contestVoteLink struct {
	RecipeTitle string
	URL         string
}

type voterContestLinks struct {
	VoterID   string
	VoterName string
	Links     []contestVoteLink
}

func generateContestFormGroups(baseAppURL, formBaseURL string, recipes []db.ContestRecipe, voterFilter, voterFilterName string) ([]voterContestLinks, error) {
	if len(recipes) == 0 {
		return nil, fmt.Errorf("list contains no recipes")
	}

	type voterInfo struct {
		id   string
		name string
	}

	var voters []voterInfo
	if voterFilter != "" {
		name := strings.TrimSpace(voterFilterName)
		if name == "" {
			name = voterFilter
		}
		voters = []voterInfo{{id: voterFilter, name: name}}
	} else {
		seenVoters := make(map[string]struct{}, len(recipes))
		for _, recipe := range recipes {
			if recipe.AuthorID == "" {
				continue
			}
			if _, exists := seenVoters[recipe.AuthorID]; !exists {
				seenVoters[recipe.AuthorID] = struct{}{}
				name := strings.TrimSpace(recipe.AuthorName)
				if name == "" {
					name = recipe.AuthorID
				}
				voters = append(voters, voterInfo{id: recipe.AuthorID, name: name})
			}
		}
	}

	cleanAppURL := strings.TrimSuffix(strings.TrimSpace(baseAppURL), "/")
	groups := make([]voterContestLinks, 0, len(voters))

	for _, voter := range voters {
		voterProfileURL := fmt.Sprintf("%s/profile/%s", cleanAppURL, voter.id)
		links := make([]contestVoteLink, 0, len(recipes))
		for _, recipe := range recipes {
			if recipe.AuthorID == voter.id {
				continue
			}
			recipeTitle := strings.TrimSpace(recipe.Title)
			if recipeTitle == "" {
				recipeTitle = recipe.ID
			}
			recipeURL := fmt.Sprintf("%s/recipes/%s", cleanAppURL, recipe.ID)
			links = append(links, contestVoteLink{
				RecipeTitle: recipeTitle,
				URL:         buildContestFormURL(formBaseURL, recipeURL, recipe.AuthorID, voterProfileURL),
			})
		}
		if len(links) > 0 {
			groups = append(groups, voterContestLinks{
				VoterID:   voter.id,
				VoterName: voter.name,
				Links:     links,
			})
		}
	}

	if len(groups) == 0 {
		if voterFilter != "" {
			return nil, fmt.Errorf("no votable recipes found for voter '%s' (all recipes in the list belong to this user)", voterFilter)
		}
		return nil, fmt.Errorf("list must contain recipes from at least 2 different participants to generate voting links")
	}

	return groups, nil
}

func buildContestFormURL(formBaseURL, recipeURL, authorID, voterProfileURL string) string {
	cleanFormURL := strings.TrimSuffix(strings.TrimSpace(formBaseURL), "?")
	return fmt.Sprintf(
		"%s?usp=pp_url&%s=%s&%s=%s&%s=%s",
		cleanFormURL,
		contestFormEntryRecipe, url.QueryEscape(recipeURL),
		contestFormEntryAuthorID, url.QueryEscape(authorID),
		contestFormEntryVoterURL, url.QueryEscape(voterProfileURL),
	)
}
