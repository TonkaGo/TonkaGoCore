package store

import (
	"context"

	"github.com/TonkaGo/TonkaGoCore/internal/core"
	"github.com/TonkaGo/TonkaGoCore/internal/store/sqlc"
)

// SameContent lists the other files with this checksum.
func (r *Assets) SameContent(ctx context.Context, checksum string, id int64) ([]core.Asset, error) {
	rows, err := r.queries.ListAssetsByChecksum(ctx, sqlc.ListAssetsByChecksumParams{Checksum: checksum, ID: id})
	if err != nil {
		return nil, mapError(err)
	}
	return mapAssets(rows), nil
}

// DuplicateAssets lists every file whose content exists more than once.
func (r *Assets) DuplicateAssets(ctx context.Context) ([]core.Asset, error) {
	rows, err := r.queries.ListDuplicateAssets(ctx)
	if err != nil {
		return nil, mapError(err)
	}
	assets := make([]core.Asset, 0, len(rows))
	for _, row := range rows {
		assets = append(assets, core.Asset{ID: row.ID, Path: row.Path, Checksum: row.Checksum})
	}
	return assets, nil
}

// DueLicenses lists licences that ended before today or end until the
// given day (both YYYY-MM-DD) and were not announced yet.
func (r *Assets) DueLicenses(ctx context.Context, today, until string) ([]core.LicenseNotice, error) {
	rows, err := r.queries.ListDueLicenses(ctx, sqlc.ListDueLicensesParams{Today: today, Until: until})
	if err != nil {
		return nil, mapError(err)
	}
	notices := make([]core.LicenseNotice, 0, len(rows))
	for _, row := range rows {
		notices = append(notices, core.LicenseNotice{
			AssetID: row.ID, Path: row.Path, CreatedBy: row.CreatedBy, Stage: row.Stage, Until: row.LicenseUntil,
		})
	}
	return notices, nil
}

// MarkLicenseNotice remembers an announced licence end.
func (r *Assets) MarkLicenseNotice(ctx context.Context, notice core.LicenseNotice) error {
	return mapError(r.queries.MarkLicenseNotice(ctx, sqlc.MarkLicenseNoticeParams{
		AssetID: notice.AssetID, Stage: notice.Stage, LicenseUntil: notice.Until,
	}))
}
