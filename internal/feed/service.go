package feed

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/cache"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/database"
	"github.com/jinsoku-architecture/jinsoku-backend/internal/common/pubsub"
	"github.com/jinsoku-architecture/jinsoku-backend/pkg/models"
	"github.com/sirupsen/logrus"
)

// Service handles feed and activity operations
type Service struct {
	db     *database.Pool
	cache  *cache.Client
	pubsub *pubsub.Client
	logger *logrus.Logger
}

// NewService creates a new feed service
func NewService(db *database.Pool, cache *cache.Client, pubsub *pubsub.Client, logger *logrus.Logger) *Service {
	return &Service{
		db:     db,
		cache:  cache,
		pubsub: pubsub,
		logger: logger,
	}
}

// CreatePost creates a new post
func (s *Service) CreatePost(ctx context.Context, req *models.CreatePostRequest) (*models.Post, error) {
	post := &models.Post{
		ID:         uuid.New(),
		UserID:     req.UserID,
		Content:    req.Content,
		MediaURLs:  req.MediaURLs,
		Visibility: req.Visibility,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	query := `
		INSERT INTO posts (id, user_id, content, media_urls, visibility, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := s.db.Exec(ctx, query,
		post.ID, post.UserID, post.Content, post.MediaURLs,
		post.Visibility, post.CreatedAt, post.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create post: %w", err)
	}

	// Publish post created event
	s.publishPostEvent(ctx, post.ID, "post_created", map[string]interface{}{
		"post_id":    post.ID.String(),
		"user_id":    post.UserID.String(),
		"visibility": post.Visibility,
	})

	return post, nil
}

// GetPost retrieves a post by ID
func (s *Service) GetPost(ctx context.Context, postID uuid.UUID) (*models.Post, error) {
	// Try cache first
	cacheKey := fmt.Sprintf("post:%s", postID.String())
	var post models.Post
	err := s.cache.GetJSON(ctx, cacheKey, &post)
	if err == nil {
		return &post, nil
	}

	query := `
		SELECT id, user_id, content, media_urls, visibility, like_count, comment_count, share_count, created_at, updated_at
		FROM posts WHERE id = $1
	`

	err = s.db.QueryRow(ctx, query, postID).Scan(
		&post.ID, &post.UserID, &post.Content, &post.MediaURLs,
		&post.Visibility, &post.LikeCount, &post.CommentCount, &post.ShareCount,
		&post.CreatedAt, &post.UpdatedAt,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("post not found")
		}
		return nil, fmt.Errorf("failed to get post: %w", err)
	}

	// Cache the result
	s.cache.SetJSON(ctx, cacheKey, &post, 15*time.Minute)

	return &post, nil
}

// GetUserPosts retrieves posts for a specific user
func (s *Service) GetUserPosts(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.Post, error) {
	query := `
		SELECT id, user_id, content, media_urls, visibility, like_count, comment_count, share_count, created_at, updated_at
		FROM posts 
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get user posts: %w", err)
	}
	defer rows.Close()

	var posts []*models.Post
	for rows.Next() {
		var post models.Post
		err := rows.Scan(
			&post.ID, &post.UserID, &post.Content, &post.MediaURLs,
			&post.Visibility, &post.LikeCount, &post.CommentCount, &post.ShareCount,
			&post.CreatedAt, &post.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan post: %w", err)
		}
		posts = append(posts, &post)
	}

	return posts, nil
}

// GetFeed generates a personalized feed for a user
func (s *Service) GetFeed(ctx context.Context, userID uuid.UUID, limit, offset int) ([]*models.Post, error) {
	// Get user's connections
	connections, err := s.getUserConnections(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user connections: %w", err)
	}

	// Add user's own posts
	userIDs := append(connections, userID)

	query := `
		SELECT p.id, p.user_id, p.content, p.media_urls, p.visibility, p.like_count, p.comment_count, p.share_count, p.created_at, p.updated_at
		FROM posts p
		WHERE p.user_id = ANY($1) AND p.visibility IN ('public', 'connections')
		ORDER BY p.created_at DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, userIDs, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get feed: %w", err)
	}
	defer rows.Close()

	var posts []*models.Post
	for rows.Next() {
		var post models.Post
		err := rows.Scan(
			&post.ID, &post.UserID, &post.Content, &post.MediaURLs,
			&post.Visibility, &post.LikeCount, &post.CommentCount, &post.ShareCount,
			&post.CreatedAt, &post.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan post: %w", err)
		}
		posts = append(posts, &post)
	}

	return posts, nil
}

// UpdatePost updates an existing post
func (s *Service) UpdatePost(ctx context.Context, postID uuid.UUID, userID uuid.UUID, req *models.UpdatePostRequest) (*models.Post, error) {
	// Verify ownership
	var isOwner bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM posts 
			WHERE id = $1 AND user_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, postID, userID).Scan(&isOwner)
	if err != nil {
		return nil, fmt.Errorf("failed to check ownership: %w", err)
	}

	if !isOwner {
		return nil, fmt.Errorf("user is not the owner of this post")
	}

	// Build update query dynamically
	updateFields := []string{}
	args := []interface{}{}
	argIndex := 1

	if req.Content != nil {
		updateFields = append(updateFields, fmt.Sprintf("content = $%d", argIndex))
		args = append(args, *req.Content)
		argIndex++
	}

	if req.MediaURLs != nil {
		updateFields = append(updateFields, fmt.Sprintf("media_urls = $%d", argIndex))
		args = append(args, *req.MediaURLs)
		argIndex++
	}

	if req.Visibility != nil {
		updateFields = append(updateFields, fmt.Sprintf("visibility = $%d", argIndex))
		args = append(args, *req.Visibility)
		argIndex++
	}

	if len(updateFields) == 0 {
		return nil, fmt.Errorf("no fields to update")
	}

	updateFields = append(updateFields, fmt.Sprintf("updated_at = $%d", argIndex))
	args = append(args, time.Now())
	argIndex++

	args = append(args, postID)

	query := fmt.Sprintf(`
		UPDATE posts 
		SET %s
		WHERE id = $%d
		RETURNING id, user_id, content, media_urls, visibility, like_count, comment_count, share_count, created_at, updated_at
	`, fmt.Sprintf("%s", updateFields[0]), argIndex)

	for i := 1; i < len(updateFields); i++ {
		query = fmt.Sprintf(`
			UPDATE posts 
			SET %s
			WHERE id = $%d
			RETURNING id, user_id, content, media_urls, visibility, like_count, comment_count, share_count, created_at, updated_at
		`, fmt.Sprintf("%s", updateFields[i]), argIndex)
	}

	var post models.Post
	err = s.db.QueryRow(ctx, query, args...).Scan(
		&post.ID, &post.UserID, &post.Content, &post.MediaURLs,
		&post.Visibility, &post.LikeCount, &post.CommentCount, &post.ShareCount,
		&post.CreatedAt, &post.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update post: %w", err)
	}

	// Clear cache
	s.cache.Delete(ctx, fmt.Sprintf("post:%s", postID.String()))

	// Publish post updated event
	s.publishPostEvent(ctx, postID, "post_updated", map[string]interface{}{
		"post_id": postID.String(),
		"user_id": userID.String(),
	})

	return &post, nil
}

// DeletePost deletes a post
func (s *Service) DeletePost(ctx context.Context, postID uuid.UUID, userID uuid.UUID) error {
	// Verify ownership
	var isOwner bool
	checkQuery := `
		SELECT EXISTS(
			SELECT 1 FROM posts 
			WHERE id = $1 AND user_id = $2
		)
	`
	err := s.db.QueryRow(ctx, checkQuery, postID, userID).Scan(&isOwner)
	if err != nil {
		return fmt.Errorf("failed to check ownership: %w", err)
	}

	if !isOwner {
		return fmt.Errorf("user is not the owner of this post")
	}

	query := `DELETE FROM posts WHERE id = $1`
	_, err = s.db.Exec(ctx, query, postID)
	if err != nil {
		return fmt.Errorf("failed to delete post: %w", err)
	}

	// Clear cache
	s.cache.Delete(ctx, fmt.Sprintf("post:%s", postID.String()))

	// Publish post deleted event
	s.publishPostEvent(ctx, postID, "post_deleted", map[string]interface{}{
		"post_id": postID.String(),
		"user_id": userID.String(),
	})

	return nil
}

// AddReaction adds a reaction to a post
func (s *Service) AddReaction(ctx context.Context, req *models.AddPostReactionRequest) (*models.PostReaction, error) {
	reaction := &models.PostReaction{
		ID:           uuid.New(),
		PostID:       req.PostID,
		UserID:       req.UserID,
		ReactionType: req.ReactionType,
		CreatedAt:    time.Now(),
	}

	// Use UPSERT to handle duplicate reactions
	query := `
		INSERT INTO post_reactions (id, post_id, user_id, reaction_type, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (post_id, user_id) 
		DO UPDATE SET reaction_type = EXCLUDED.reaction_type, created_at = EXCLUDED.created_at
		RETURNING id, post_id, user_id, reaction_type, created_at
	`

	err := s.db.QueryRow(ctx, query,
		reaction.ID, reaction.PostID, reaction.UserID, reaction.ReactionType, reaction.CreatedAt,
	).Scan(
		&reaction.ID, &reaction.PostID, &reaction.UserID, &reaction.ReactionType, &reaction.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add reaction: %w", err)
	}

	// Update post reaction count
	s.updatePostReactionCount(ctx, req.PostID)

	// Publish reaction event
	s.publishReactionEvent(ctx, req.PostID, req.UserID, "reaction_added", map[string]interface{}{
		"post_id":       req.PostID.String(),
		"user_id":       req.UserID.String(),
		"reaction_type": req.ReactionType,
	})

	return reaction, nil
}

// RemoveReaction removes a reaction from a post
func (s *Service) RemoveReaction(ctx context.Context, postID, userID uuid.UUID) error {
	query := `DELETE FROM post_reactions WHERE post_id = $1 AND user_id = $2`
	_, err := s.db.Exec(ctx, query, postID, userID)
	if err != nil {
		return fmt.Errorf("failed to remove reaction: %w", err)
	}

	// Update post reaction count
	s.updatePostReactionCount(ctx, postID)

	// Publish reaction removed event
	s.publishReactionEvent(ctx, postID, userID, "reaction_removed", map[string]interface{}{
		"post_id": postID.String(),
		"user_id": userID.String(),
	})

	return nil
}

// CreateComment creates a comment on a post
func (s *Service) CreateComment(ctx context.Context, req *models.CreateCommentRequest) (*models.Comment, error) {
	comment := &models.Comment{
		ID:        uuid.New(),
		PostID:    req.PostID,
		UserID:    req.UserID,
		Content:   req.Content,
		ParentID:  req.ParentID,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	query := `
		INSERT INTO comments (id, post_id, user_id, content, parent_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := s.db.Exec(ctx, query,
		comment.ID, comment.PostID, comment.UserID, comment.Content,
		comment.ParentID, comment.CreatedAt, comment.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create comment: %w", err)
	}

	// Update post comment count
	s.updatePostCommentCount(ctx, req.PostID)

	// Publish comment event
	s.publishCommentEvent(ctx, comment.ID, "comment_created", map[string]interface{}{
		"comment_id": comment.ID.String(),
		"post_id":    comment.PostID.String(),
		"user_id":    comment.UserID.String(),
		"content":    comment.Content,
	})

	return comment, nil
}

// GetPostComments retrieves comments for a post
func (s *Service) GetPostComments(ctx context.Context, postID uuid.UUID, limit, offset int) ([]*models.Comment, error) {
	query := `
		SELECT id, post_id, user_id, content, parent_id, created_at, updated_at
		FROM comments 
		WHERE post_id = $1
		ORDER BY created_at ASC
		LIMIT $2 OFFSET $3
	`

	rows, err := s.db.Query(ctx, query, postID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to get comments: %w", err)
	}
	defer rows.Close()

	var comments []*models.Comment
	for rows.Next() {
		var comment models.Comment
		err := rows.Scan(
			&comment.ID, &comment.PostID, &comment.UserID, &comment.Content,
			&comment.ParentID, &comment.CreatedAt, &comment.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan comment: %w", err)
		}
		comments = append(comments, &comment)
	}

	return comments, nil
}

// SharePost shares a post
func (s *Service) SharePost(ctx context.Context, req *models.SharePostRequest) (*models.Post, error) {
	// Verify original post exists
	_, err := s.GetPost(ctx, req.PostID)
	if err != nil {
		return nil, fmt.Errorf("failed to get original post: %w", err)
	}

	// Create new post as a share
	sharePost := &models.Post{
		ID:         uuid.New(),
		UserID:     req.UserID,
		Content:    req.Content, // Optional comment on the share
		MediaURLs:  []string{},  // Shares don't have media
		Visibility: req.Visibility,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	query := `
		INSERT INTO posts (id, user_id, content, media_urls, visibility, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err = s.db.Exec(ctx, query,
		sharePost.ID, sharePost.UserID, sharePost.Content, sharePost.MediaURLs,
		sharePost.Visibility, sharePost.CreatedAt, sharePost.UpdatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create share: %w", err)
	}

	// Update original post share count
	s.updatePostShareCount(ctx, req.PostID)

	// Publish share event
	s.publishPostEvent(ctx, sharePost.ID, "post_shared", map[string]interface{}{
		"post_id":          sharePost.ID.String(),
		"user_id":          req.UserID.String(),
		"original_post_id": req.PostID.String(),
	})

	return sharePost, nil
}

// getUserConnections gets user's connections for feed generation
func (s *Service) getUserConnections(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	query := `
		SELECT connected_user_id 
		FROM connections 
		WHERE user_id = $1 AND status = 'accepted'
		UNION
		SELECT user_id 
		FROM connections 
		WHERE connected_user_id = $1 AND status = 'accepted'
	`

	rows, err := s.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}
	defer rows.Close()

	var connections []uuid.UUID
	for rows.Next() {
		var connectedUserID uuid.UUID
		err := rows.Scan(&connectedUserID)
		if err != nil {
			return nil, fmt.Errorf("failed to scan connection: %w", err)
		}
		connections = append(connections, connectedUserID)
	}

	return connections, nil
}

// updatePostReactionCount updates the reaction count for a post
func (s *Service) updatePostReactionCount(ctx context.Context, postID uuid.UUID) {
	query := `
		UPDATE posts 
		SET like_count = (
			SELECT COUNT(*) 
			FROM post_reactions 
			WHERE post_id = $1
		)
		WHERE id = $1
	`

	_, err := s.db.Exec(ctx, query, postID)
	if err != nil {
		s.logger.Errorf("Failed to update post reaction count: %v", err)
	}
}

// updatePostCommentCount updates the comment count for a post
func (s *Service) updatePostCommentCount(ctx context.Context, postID uuid.UUID) {
	query := `
		UPDATE posts 
		SET comment_count = (
			SELECT COUNT(*) 
			FROM comments 
			WHERE post_id = $1
		)
		WHERE id = $1
	`

	_, err := s.db.Exec(ctx, query, postID)
	if err != nil {
		s.logger.Errorf("Failed to update post comment count: %v", err)
	}
}

// updatePostShareCount updates the share count for a post
func (s *Service) updatePostShareCount(ctx context.Context, postID uuid.UUID) {
	query := `
		UPDATE posts 
		SET share_count = share_count + 1
		WHERE id = $1
	`

	_, err := s.db.Exec(ctx, query, postID)
	if err != nil {
		s.logger.Errorf("Failed to update post share count: %v", err)
	}
}

// publishPostEvent publishes post events to NATS
func (s *Service) publishPostEvent(ctx context.Context, postID uuid.UUID, eventType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":      eventType,
		"post_id":   postID.String(),
		"timestamp": time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("feed.posts.%s", postID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishReactionEvent publishes reaction events to NATS
func (s *Service) publishReactionEvent(ctx context.Context, postID, userID uuid.UUID, eventType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":      eventType,
		"post_id":   postID.String(),
		"user_id":   userID.String(),
		"timestamp": time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("feed.reactions.%s", postID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}

// publishCommentEvent publishes comment events to NATS
func (s *Service) publishCommentEvent(ctx context.Context, commentID uuid.UUID, eventType string, data map[string]interface{}) {
	event := map[string]interface{}{
		"type":       eventType,
		"comment_id": commentID.String(),
		"timestamp":  time.Now().UTC(),
	}

	// Merge additional data
	for k, v := range data {
		event[k] = v
	}

	subject := fmt.Sprintf("feed.comments.%s", commentID.String())
	s.pubsub.PublishJSON(ctx, subject, event)
}
