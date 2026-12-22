package service

import (
	"context"
	"errors"
	"time"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// RestoreSnapshot applies the saved content to the new unpublished document.
// The recycle bin keeps its original entry until every step succeeds.
func (s *DocumentService) RestoreSnapshot(ctx context.Context, access core.UserAccess, created core.Document, snap core.DocumentSnapshot, extras *ElementExtrasService) (err error) {
	if !access.IsAdmin || created.Published {
		return core.ErrForbidden
	}
	defer func() {
		if err == nil {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		err = errors.Join(err, s.discardIncompleteRestore(cleanup, created))
	}()
	if created.Path != snap.Path || created.SiteID != snap.SiteID {
		return core.ErrConflict
	}
	if _, err = s.UpdateSettings(ctx, access, created.ID, snap.Document); err != nil {
		return err
	}
	for _, property := range snap.Properties {
		if extras == nil {
			return core.ErrConflict
		}
		if err = extras.SetProperty(ctx, access, core.ElementKindDocument, created.ID, created.Path, property); err != nil {
			return err
		}
	}
	if len(snap.Editables) > 0 {
		if _, err = s.SaveEditables(ctx, access, access.UserID, created.ID, snap.Editables); err != nil {
			return err
		}
	}
	// Legacy snapshots may point to a group that has since been reused.
	if group := snap.TranslationGroupID; group != nil && snap.ContentVersion >= 1 {
		members, e := s.documents.ListByTranslationGroup(ctx, *group)
		if e != nil {
			return e
		}
		for _, member := range members {
			if member.Type != created.Type || member.Language == created.Language {
				return core.ErrConflict
			}
		}
		// Keep the group even when all siblings are still in the bin.
		return s.documents.LinkTranslation(ctx, created.ID, group)
	}
	return nil
}

// Remove only the newly created leaf. Never recursively delete a subtree
// or produce a second snapshot when a validator or bundle rejects a save.
func (s *DocumentService) discardIncompleteRestore(ctx context.Context, created core.Document) error {
	current, err := s.documents.Get(ctx, created.ID)
	if err != nil || current == nil {
		return err
	}
	if current.Published || current.Path != created.Path {
		return core.ErrConflict
	}
	children, err := s.documents.ListChildren(ctx, created.ID)
	if err != nil {
		return err
	}
	if len(children) != 0 {
		return core.ErrConflict
	}
	if err = s.documents.DeleteSubtree(ctx, []int64{created.ID}, nil, 0); err != nil {
		return err
	}
	s.cleanupExtras(ctx, created.ID)
	_, versionsErr := s.versions.DeleteAll(ctx, core.ElementDocument, created.ID)
	_, draftErr := s.versions.DeleteDraftsForElement(ctx, core.ElementDocument, created.ID)
	return errors.Join(versionsErr, draftErr)
}
