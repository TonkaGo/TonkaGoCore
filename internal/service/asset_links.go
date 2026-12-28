package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
)

// Files of published documents are public by their plain address. Files
// that only data objects, properties or selected folders use are not: a
// page has to output them. The renderer then signs the address, and the
// delivery accepts it while the published object, property or folder
// selection exists. So a template that shows the image of a product does
// not open the other files of that product.
//
// Images of published documents are public as thumbnails only. Their
// original needs a signed address or a link in the content.

const assetLinkParam = "s"

// Delivery routes a signature is valid for: a signed thumbnail does not
// open the original file or another configuration.
const AssetLinkContent = "asset"

// AssetLinkThumbnail is the link target of one thumbnail configuration.
func AssetLinkThumbnail(config string) string { return "thumb/" + config }

// AssetLinkVideo is the link target of one video configuration.
func AssetLinkVideo(config string) string { return "video-thumb/" + config }

func assetLinkSignature(secret, target string, assetID int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "asset-link\x00%s\x00%d", target, assetID)
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// AssetLinkSigned reports whether a request carries the signature of
// its file address.
func AssetLinkSigned(secret, target string, assetID int64, query url.Values) bool {
	signature := query.Get(assetLinkParam)
	return secret != "" && signature != "" &&
		hmac.Equal([]byte(signature), []byte(assetLinkSignature(secret, target, assetID)))
}

// AssetLinkSigner returns the function that signs the file addresses of
// one render. Files of published objects, properties and selected
// folders and the originals of images need a signature, all others keep
// their plain address; the answer is remembered per file, a page repeats
// its images.
func AssetLinkSigner(ctx context.Context, assets *AssetService, secret string) func(address, target string, assetID int64) string {
	type file struct {
		id       int64
		original bool
	}
	used := map[file]bool{}
	return func(address, target string, assetID int64) string {
		if assets == nil || secret == "" || assetID < 1 {
			return address
		}
		key := file{assetID, target == AssetLinkContent}
		sign, known := used[key]
		if !known {
			var err error
			if sign, err = assets.needsSignature(ctx, assetID, key.original); err != nil {
				slog.Warn("asset link not signed", "asset", assetID, "error", err)
			}
			used[key] = sign
		}
		if !sign {
			return address
		}
		return AddQuery(address, assetLinkParam+"="+assetLinkSignature(secret, target, assetID))
	}
}

func (s *AssetService) needsSignature(ctx context.Context, id int64, original bool) (bool, error) {
	if original {
		asset, err := s.assets.Get(ctx, id)
		if err != nil || asset == nil {
			return false, err
		}
		if originalNeedsLink(asset) {
			return true, nil
		}
	}
	return s.usedByPublishedOutput(ctx, id)
}

// originalNeedsLink reports files whose original stays closed when a page
// only shows them. SVG files are used as they are.
func originalNeedsLink(asset *core.Asset) bool {
	return asset.Type == core.AssetTypeImage && asset.MimeType != "image/svg+xml"
}

// AddQuery appends a query to an address that may already have one.
func AddQuery(address, query string) string {
	if strings.Contains(address, "?") {
		return address + "&" + query
	}
	return address + "?" + query
}

// publiclyDeliverable decides the anonymous access to a file: used by a
// published document, or requested with a signed link while a published
// object, a property or a selected folder uses it.
func (s *AssetService) publiclyDeliverable(ctx context.Context, id int64, signed bool) (bool, error) {
	public, err := s.assets.HasPublicReference(ctx, id)
	if err != nil || public || !signed {
		return public, err
	}
	return s.usedByPublishedOutput(ctx, id)
}

func (s *AssetService) usedByPublishedOutput(ctx context.Context, id int64) (bool, error) {
	used, err := s.assets.UsedByPublishedObject(ctx, id)
	if err != nil || used {
		return used, err
	}
	return s.assets.UsedByPublishedPage(ctx, id)
}

// PageMayShow reports whether public templates may receive the file from
// a property or a folder: it is public anyway, or a published page
// refers to it or to one of its folders. Its address still needs the
// signature of the page.
func (s *AssetService) PageMayShow(ctx context.Context, id int64) (bool, error) {
	public, err := s.assets.HasPublicReference(ctx, id)
	if err != nil || public {
		return public, err
	}
	return s.assets.UsedByPublishedPage(ctx, id)
}
