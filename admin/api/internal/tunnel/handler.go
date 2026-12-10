package tunnel

import (
	"errors"
	"log/slog"
	"net/http"

	httpx "github.com/eetr-ai/home-lab/admin/api/internal/http"
)

// Handler exposes the tunnel's status over HTTP.
type Handler struct {
	service *Service
}

// NewHandler builds the handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// Register adds the tunnel route to a mux that already requires a verified
// caller.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/tunnel", h.readStatus)
}

// readStatus returns what each Cloudflare tunnel connector reports.
//
//	@Summary		Read Cloudflare tunnel status
//	@Description	Each cloudflared connector: whether it is ready, how many edge
//	@Description	connections it holds and which Cloudflare data centres they reach,
//	@Description	and how many requests and errors it has proxied since it started.
//	@Description
//	@Description	A connector that is not running or does not answer is still listed,
//	@Description	with problem saying why and the counts left at zero; only failing to
//	@Description	list the connectors at all fails the request.
//	@Tags			tunnel
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	tunnel.Status
//	@Failure		401	{object}	http.ErrorBody
//	@Failure		502	{object}	http.ErrorBody
//	@Router			/api/tunnel [get]
func (h *Handler) readStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.service.ReadStatus(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, status)
}

func respondError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrUnavailable) {
		slog.Error("tunnel status unavailable", slog.Any("error", err))
		httpx.Error(w, http.StatusBadGateway, "unavailable", "the tunnel's connectors could not be listed")
		return
	}
	slog.Error("tunnel status failed", slog.Any("error", err))
	httpx.Error(w, http.StatusInternalServerError, "internal", "reading the tunnel's status failed")
}
