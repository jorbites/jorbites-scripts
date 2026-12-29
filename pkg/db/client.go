package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type ContestRecipe struct {
	ID         string
	Title      string
	AuthorID   string
	AuthorName string
}

type PublicList struct {
	ID        string
	Name      string
	IsPrivate bool
	Recipes   []ContestRecipe
}

type DBClient interface {
	AssignBadgeToUser(ctx context.Context, userID string, badgeName string) error
	DeleteBadgeFromUser(ctx context.Context, userID string, badgeName string) error
	GetUserBadges(ctx context.Context, userID string) (badges []string, userName string, userEmail string, err error)
	GetPublicList(ctx context.Context, listID string) (*PublicList, error)
	Close(ctx context.Context) error
}

type MongoClient struct {
	client *mongo.Client
	db     *mongo.Database
}

func NewMongoClient(ctx context.Context, uri string, dbName string) (*MongoClient, error) {
	if uri == "" {
		return nil, errors.New("mongodb connection URI cannot be empty")
	}

	if dbName == "" {
		dbName = ParseDatabaseNameFromURI(uri)
		if dbName == "" {
			dbName = "example"
		}
	}

	clientOpts := options.Client().ApplyURI(uri)
	client, err := mongo.Connect(clientOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to mongodb: %w", err)
	}

	err = client.Ping(ctx, nil)
	if err != nil {
		_ = client.Disconnect(ctx)
		return nil, fmt.Errorf("failed to ping mongodb: %w", err)
	}

	db := client.Database(dbName)

	return &MongoClient{
		client: client,
		db:     db,
	}, nil
}

func (m *MongoClient) Close(ctx context.Context) error {
	return m.client.Disconnect(ctx)
}

func (m *MongoClient) AssignBadgeToUser(ctx context.Context, userID string, badgeName string) error {
	objID, err := bson.ObjectIDFromHex(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID '%s': %w", userID, err)
	}

	collection := m.db.Collection("User")

	filter := bson.D{{Key: "_id", Value: objID}}
	update := bson.D{{Key: "$addToSet", Value: bson.D{{Key: "badges", Value: badgeName}}}}

	result, err := collection.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("failed to update user badges: %w", err)
	}

	if result.MatchedCount == 0 {
		return fmt.Errorf("user not found with ID '%s'", userID)
	}

	return nil
}

func (m *MongoClient) DeleteBadgeFromUser(ctx context.Context, userID string, badgeName string) error {
	objID, err := bson.ObjectIDFromHex(userID)
	if err != nil {
		return fmt.Errorf("invalid user ID '%s': %w", userID, err)
	}

	collection := m.db.Collection("User")

	filter := bson.D{{Key: "_id", Value: objID}}
	update := bson.D{{Key: "$pull", Value: bson.D{{Key: "badges", Value: badgeName}}}}

	result, err := collection.UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("failed to update user badges: %w", err)
	}

	if result.MatchedCount == 0 {
		return fmt.Errorf("user not found with ID '%s'", userID)
	}

	return nil
}

func (m *MongoClient) GetUserBadges(ctx context.Context, userID string) (badges []string, userName string, userEmail string, err error) {
	objID, err := bson.ObjectIDFromHex(userID)
	if err != nil {
		return nil, "", "", fmt.Errorf("invalid user ID '%s': %w", userID, err)
	}

	collection := m.db.Collection("User")
	filter := bson.D{{Key: "_id", Value: objID}}

	projection := bson.D{
		{Key: "name", Value: 1},
		{Key: "email", Value: 1},
		{Key: "badges", Value: 1},
	}
	opts := options.FindOne().SetProjection(projection)

	var result struct {
		Name   string   `bson:"name"`
		Email  string   `bson:"email"`
		Badges []string `bson:"badges"`
	}

	err = collection.FindOne(ctx, filter, opts).Decode(&result)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, "", "", fmt.Errorf("user not found with ID '%s'", userID)
		}
		return nil, "", "", fmt.Errorf("failed to fetch user: %w", err)
	}

	name := result.Name
	if name == "" {
		name = "Unnamed User"
	}

	userBadges := result.Badges
	if userBadges == nil {
		userBadges = []string{}
	}

	return userBadges, name, result.Email, nil
}

func (m *MongoClient) GetPublicList(ctx context.Context, listID string) (*PublicList, error) {
	objID, err := bson.ObjectIDFromHex(listID)
	if err != nil {
		return nil, fmt.Errorf("invalid list ID '%s': %w", listID, err)
	}

	listCollection := m.db.Collection("List")
	listFilter := bson.D{{Key: "_id", Value: objID}}
	listProjection := bson.D{
		{Key: "name", Value: 1},
		{Key: "isPrivate", Value: 1},
		{Key: "recipeIds", Value: 1},
	}

	var listDoc struct {
		Name      string          `bson:"name"`
		IsPrivate *bool           `bson:"isPrivate"`
		RecipeIDs []bson.ObjectID `bson:"recipeIds"`
	}

	err = listCollection.FindOne(ctx, listFilter, options.FindOne().SetProjection(listProjection)).Decode(&listDoc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, fmt.Errorf("list not found with ID '%s'", listID)
		}
		return nil, fmt.Errorf("failed to fetch list: %w", err)
	}

	if listDoc.IsPrivate == nil || *listDoc.IsPrivate {
		return nil, fmt.Errorf("list '%s' is private; only public lists can be used for contest voting", listID)
	}

	publicList := &PublicList{
		ID:        listID,
		Name:      listDoc.Name,
		IsPrivate: false,
		Recipes:   []ContestRecipe{},
	}

	if len(listDoc.RecipeIDs) == 0 {
		return publicList, nil
	}

	recipeCollection := m.db.Collection("Recipe")
	recipeFilter := bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: listDoc.RecipeIDs}}}}
	recipeProjection := bson.D{
		{Key: "title", Value: 1},
		{Key: "userId", Value: 1},
	}

	cursor, err := recipeCollection.Find(ctx, recipeFilter, options.Find().SetProjection(recipeProjection))
	if err != nil {
		return nil, fmt.Errorf("failed to fetch list recipes: %w", err)
	}
	defer func() { _ = cursor.Close(ctx) }()

	recipesByID := make(map[string]ContestRecipe, len(listDoc.RecipeIDs))
	authorObjIDs := make([]bson.ObjectID, 0, len(listDoc.RecipeIDs))
	seenAuthorIDs := make(map[string]struct{}, len(listDoc.RecipeIDs))
	for cursor.Next(ctx) {
		var recipeDoc struct {
			ID     bson.ObjectID `bson:"_id"`
			Title  string        `bson:"title"`
			UserID bson.ObjectID `bson:"userId"`
		}
		if err := cursor.Decode(&recipeDoc); err != nil {
			return nil, fmt.Errorf("failed to decode recipe: %w", err)
		}
		idHex := recipeDoc.ID.Hex()
		authorHex := recipeDoc.UserID.Hex()
		recipesByID[idHex] = ContestRecipe{
			ID:       idHex,
			Title:    recipeDoc.Title,
			AuthorID: authorHex,
		}
		if _, exists := seenAuthorIDs[authorHex]; !exists {
			seenAuthorIDs[authorHex] = struct{}{}
			authorObjIDs = append(authorObjIDs, recipeDoc.UserID)
		}
	}
	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate list recipes: %w", err)
	}

	authorNames := make(map[string]string, len(authorObjIDs))
	if len(authorObjIDs) > 0 {
		userCollection := m.db.Collection("User")
		userFilter := bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: authorObjIDs}}}}
		userProjection := bson.D{{Key: "name", Value: 1}}

		userCursor, err := userCollection.Find(ctx, userFilter, options.Find().SetProjection(userProjection))
		if err != nil {
			return nil, fmt.Errorf("failed to fetch recipe authors: %w", err)
		}
		defer func() { _ = userCursor.Close(ctx) }()

		for userCursor.Next(ctx) {
			var userDoc struct {
				ID   bson.ObjectID `bson:"_id"`
				Name string        `bson:"name"`
			}
			if err := userCursor.Decode(&userDoc); err != nil {
				return nil, fmt.Errorf("failed to decode recipe author: %w", err)
			}
			if userDoc.Name != "" {
				authorNames[userDoc.ID.Hex()] = userDoc.Name
			}
		}
		if err := userCursor.Err(); err != nil {
			return nil, fmt.Errorf("failed to iterate recipe authors: %w", err)
		}
	}

	seen := make(map[string]struct{}, len(listDoc.RecipeIDs))
	for _, recipeObjID := range listDoc.RecipeIDs {
		idHex := recipeObjID.Hex()
		if _, dup := seen[idHex]; dup {
			continue
		}
		if recipe, ok := recipesByID[idHex]; ok {
			seen[idHex] = struct{}{}
			if name, hasName := authorNames[recipe.AuthorID]; hasName {
				recipe.AuthorName = name
			}
			publicList.Recipes = append(publicList.Recipes, recipe)
		}
	}

	return publicList, nil
}

func ParseDatabaseNameFromURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return ""
	}

	path := strings.TrimPrefix(u.Path, "/")
	if path == "" {
		return ""
	}

	parts := strings.Split(path, "/")
	return parts[0]
}
