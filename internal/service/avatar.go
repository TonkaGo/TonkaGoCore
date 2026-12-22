package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"
	"net/http"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/imaging"
)

const (
	// MaxAvatarBytes bounds an uploaded profile picture.
	MaxAvatarBytes = 5 << 20
	// AvatarType is the format every profile picture is stored in.
	AvatarType = "image/png"

	avatarSize    = 256
	maxAvatarSide = 4096
)

// AvatarStore keeps the profile pictures.
type AvatarStore interface {
	SetAvatar(ctx context.Context, id int64, image []byte, hash string) error
	DeleteAvatar(ctx context.Context, id int64) error
	Avatar(ctx context.Context, id int64) ([]byte, error)
}

// AvatarService manages the profile pictures of the users.
type AvatarService struct {
	store AvatarStore
	// slots bounds the pictures decoded at the same time.
	slots chan struct{}
}

func NewAvatarService(store AvatarStore) *AvatarService {
	return &AvatarService{store: store, slots: make(chan struct{}, 2)}
}

// Set replaces the picture of the signed-in user and returns its hash.
func (s *AvatarService) Set(ctx context.Context, access core.UserAccess, upload []byte) (string, error) {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	image, err := avatarImage(ctx, upload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(image)
	hash := hex.EncodeToString(sum[:8])
	return hash, s.store.SetAvatar(ctx, access.UserID, image, hash)
}

// Delete removes the picture of the signed-in user.
func (s *AvatarService) Delete(ctx context.Context, access core.UserAccess) error {
	return s.store.DeleteAvatar(ctx, access.UserID)
}

// Get returns the picture of a user: the own one, or any with the right to
// manage users.
func (s *AvatarService) Get(ctx context.Context, access core.UserAccess, id int64) ([]byte, error) {
	if access.UserID != id && !access.HasPermission(PermissionUsersManage) {
		return nil, core.ErrForbidden
	}
	return s.store.Avatar(ctx, id)
}

// avatarImage reads the pixels of an upload and draws them into a new square
// PNG. Nothing of the uploaded file is kept: no metadata, no appended data
// and no script. The file name and the declared type play no role, and
// vector images are refused.
func avatarImage(ctx context.Context, upload []byte) ([]byte, error) {
	if len(upload) > MaxAvatarBytes {
		return nil, avatarError("The picture is larger than 5 MB.")
	}
	switch http.DetectContentType(upload) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return nil, avatarError("Upload a JPEG, PNG, GIF or WebP picture.")
	}
	width, height, err := imaging.DecodeDimensions(upload)
	if err != nil {
		return nil, avatarError("Upload a JPEG, PNG, GIF or WebP picture.")
	}
	if width > maxAvatarSide || height > maxAvatarSide {
		return nil, avatarError("The picture may have at most 4096 pixels per side.")
	}
	image, err := imaging.ProcessContext(ctx, upload, imaging.Operation{
		Width: avatarSize, Height: avatarSize, Mode: "focus", FocusX: 50, FocusY: 50, Format: "png",
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, avatarError("The picture is damaged and cannot be read.")
	}
	if _, err := png.DecodeConfig(bytes.NewReader(image)); err != nil {
		return nil, fmt.Errorf("encode avatar: %w", err)
	}
	return image, nil
}

func avatarError(message string) error {
	return &ValidationError{Message: message, Fields: map[string][]string{"file": {"invalid"}}}
}
