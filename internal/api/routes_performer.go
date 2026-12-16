package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/stashapp/stash/pkg/logger"
	"github.com/stashapp/stash/pkg/models"
	"github.com/stashapp/stash/pkg/utils"
)

type PerformerFinder interface {
	models.PerformerGetter
	GetImage(ctx context.Context, performerID int) ([]byte, error)
}

type sfwConfig interface {
	GetSFWContentMode() bool
}

type performerRoutes struct {
	routes
	performerFinder PerformerFinder
	sfwConfig       sfwConfig
}

func (rs performerRoutes) Routes() chi.Router {
	r := chi.NewRouter()

	r.Route("/{performerId}", func(r chi.Router) {
		r.Use(rs.PerformerCtx)
		r.Get("/image", rs.Image)
	})

	return r
}

func (rs performerRoutes) Image(w http.ResponseWriter, r *http.Request) {
	performer := r.Context().Value(performerKey).(*models.Performer)
	defaultParam := r.URL.Query().Get("default")

	var image []byte
	if defaultParam != "true" {
		if rs.serveStoredImage(w, r, performer.ID) {
			return
		}

		readTxnErr := rs.withReadTxn(r, func(ctx context.Context) error {
			var err error
			image, err = rs.performerFinder.GetImage(ctx, performer.ID)
			return err
		})
		if errors.Is(readTxnErr, context.Canceled) {
			return
		}
		if readTxnErr != nil {
			logger.Warnf("read transaction error on fetch performer image: %v", readTxnErr)
		}
	}

	if len(image) == 0 {
		image = getDefaultPerformerImage(performer.Name, performer.Gender, rs.sfwConfig.GetSFWContentMode())
	}

	utils.ServeImage(w, r, image)
}

// imageChecksumGetter is implemented by stores that can name an image blob
// without reading it (sqlite.PerformerStore).
type imageChecksumGetter interface {
	GetImageChecksum(ctx context.Context, performerID int) (string, error)
}

// serveStoredImage answers a revalidation with 304 or hands a blob on disk to
// the reverse proxy, both without loading the image. It reports whether the
// response was written.
func (rs performerRoutes) serveStoredImage(w http.ResponseWriter, r *http.Request, performerID int) bool {
	getter, ok := rs.performerFinder.(imageChecksumGetter)
	if !ok {
		return false
	}

	var checksum string
	if err := rs.withReadTxn(r, func(ctx context.Context) error {
		var err error
		checksum, err = getter.GetImageChecksum(ctx, performerID)
		return err
	}); err != nil {
		return false
	}

	return utils.ServeImageByChecksum(w, r, checksum)
}

func (rs performerRoutes) PerformerCtx(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		performerID, err := strconv.Atoi(chi.URLParam(r, "performerId"))
		if err != nil {
			http.Error(w, http.StatusText(404), 404)
			return
		}

		var performer *models.Performer
		_ = rs.withReadTxn(r, func(ctx context.Context) error {
			var err error
			performer, err = rs.performerFinder.Find(ctx, performerID)
			return err
		})
		if performer == nil {
			http.Error(w, http.StatusText(404), 404)
			return
		}

		ctx := context.WithValue(r.Context(), performerKey, performer)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
