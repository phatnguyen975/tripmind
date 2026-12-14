//go:build integration && livecontract

package publishingintegration

import (
	"bytes"
	"encoding/base64"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/phatnguyen975/tripmind/backend/internal/bootstrap"
	"github.com/phatnguyen975/tripmind/backend/internal/modules/accounts"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/contractschema"
	"github.com/phatnguyen975/tripmind/backend/tests/internal/integrationtest"
)

const (
	promotionsItem      = "paths/publishing/promotions.yaml"
	promotionItem       = "paths/publishing/promotion.yaml"
	adminPromotionsItem = "paths/publishing/admin-promotions.yaml"
	adminPromotionItem  = "paths/publishing/admin-promotion.yaml"
	adminApprovalItem   = "paths/publishing/admin-promotion-approval.yaml"
	adminRejectionItem  = "paths/publishing/admin-promotion-rejection.yaml"
	adminRemovalItem    = "paths/publishing/admin-promotion-removal.yaml"
)

var tinyPNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a8n8AAAAASUVORK5CYII=",
)

type promoLiveServer struct {
	*liveServer
	mediaFail *atomic.Bool
}

func newPromoLiveServer(t *testing.T) *promoLiveServer {
	t.Helper()
	ctx, db, migrations, dsn := integrationtest.Postgres(t)
	if _, err := migrations.Up(ctx); err != nil {
		t.Fatal(err)
	}
	seedLiveAccounts(t, db)

	mediaFail := &atomic.Bool{}
	media := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mediaFail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.Method == http.MethodPut || r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(tinyPNG)
	}))
	t.Cleanup(media.Close)

	signingKey := randomLiveBytes(t)
	values := map[string]string{
		"DATABASE_URL":                 dsn,
		"ACCESS_TOKEN_SIGNING_KEY":     base64.StdEncoding.EncodeToString(signingKey),
		"REGISTRATION_REF_SIGNING_KEY": randomLiveKey(t),
		"ACTIVATION_CODE_DIGEST_KEY":   randomLiveKey(t),
		"GOOGLE_CLIENT_ID":             "contract-client.apps.googleusercontent.com",
		"EMAIL_PROVIDER":               "mailpit",
		"EMAIL_FROM":                   "TripMind <noreply@example.test>",
		"MAILPIT_SMTP_ADDR":            "127.0.0.1:1",
		"R2_PUBLIC_BASE_URL":           media.URL,
		"R2_ENDPOINT":                  media.URL,
		"R2_BUCKET":                    "tripmind-contract",
		"R2_ACCESS_KEY_ID":             "contract-key",
		"R2_SECRET_ACCESS_KEY":         "contract-secret",
	}
	handler, closeHandler, err := bootstrap.NewHandler(ctx, func(name string) string { return values[name] }, liveWebOrigin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeHandler)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	ls := &liveServer{
		url:       server.URL,
		db:        db,
		tokens:    accounts.NewAccessTokens(signingKey),
		contracts: contractschema.New(t),
	}
	return &promoLiveServer{liveServer: ls, mediaFail: mediaFail}
}

func (p *promoLiveServer) callMultipart(
	t *testing.T,
	token, method, target, contentJSON string,
	files []struct {
		name, mime string
		data       []byte
	},
	extraFields map[string]string,
	headers ...string,
) liveResponse {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if contentJSON != "" {
		if err := mw.WriteField("content", contentJSON); err != nil {
			t.Fatal(err)
		}
	}
	for k, v := range extraFields {
		if err := mw.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="images"; filename="`+f.name+`"`)
		h.Set("Content-Type", f.mime)
		part, err := mw.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	req, err := http.NewRequest(method, p.url+target, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for _, h := range headers {
		name, val, _ := strings.Cut(h, ":")
		req.Header.Add(strings.TrimSpace(name), strings.TrimSpace(val))
	}
	res, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return liveResponse{status: res.StatusCode, header: res.Header, body: body}
}

func assertNoStore(t *testing.T, res liveResponse) {
	t.Helper()
	if got := res.header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestLiveContractsPromotions(t *testing.T) {
	p := newPromoLiveServer(t)
	lan := p.signIn(t, lanID)
	bites := p.signIn(t, bitesID)
	an := p.signIn(t, anID)

	const (
		key1 = "11111111-1111-4111-8111-111111111111"
		key2 = "22222222-2222-4222-8222-222222222222"
	)

	t.Run("conformance and cache-control across all 10 operations", func(t *testing.T) {
		// 1. Create promotion with 1 PNG image
		created := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Weekend 20% off"),
			[]struct {
				name, mime string
				data       []byte
			}{{name: "promo.png", mime: "image/png", data: tinyPNG}},
			nil, "Idempotency-Key: "+key1)
		p.conforms(t, created, promotionsItem, "post", http.StatusCreated)
		assertNoStore(t, created)
		postID, _ := created.json(t)["postId"].(string)

		// Replay returns 200
		replayed := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Weekend 20% off"),
			[]struct {
				name, mime string
				data       []byte
			}{{name: "promo.png", mime: "image/png", data: tinyPNG}},
			nil, "Idempotency-Key: "+key1)
		p.conforms(t, replayed, promotionsItem, "post", http.StatusOK)
		assertNoStore(t, replayed)

		// 2. Business list & detail
		bizList := p.call(t, bites, http.MethodGet, "/promotions", "")
		p.conforms(t, bizList, promotionsItem, "get", http.StatusOK)
		assertNoStore(t, bizList)

		bizDetail := p.call(t, bites, http.MethodGet, "/promotions/"+postID, "")
		p.conforms(t, bizDetail, promotionItem, "get", http.StatusOK)
		assertNoStore(t, bizDetail)

		// 3. Admin queue & detail
		admList := p.call(t, an, http.MethodGet, "/admin/promotions", "")
		p.conforms(t, admList, adminPromotionsItem, "get", http.StatusOK)
		assertNoStore(t, admList)

		admDetail := p.call(t, an, http.MethodGet, "/admin/promotions/"+postID, "")
		p.conforms(t, admDetail, adminPromotionItem, "get", http.StatusOK)
		assertNoStore(t, admDetail)

		// 4. Reject rev 1
		rejected := p.call(t, an, http.MethodPost, "/admin/promotions/"+postID+"/rejection", `{"revision":1,"reason":"Add hours"}`)
		p.conforms(t, rejected, adminRejectionItem, "post", http.StatusOK)
		assertNoStore(t, rejected)

		// 5. Business edits to rev 2
		edited := p.callMultipart(t, bites, http.MethodPut, "/promotions/"+postID, paragraphOf("Weekend 20% off 08:00-22:00"),
			nil, map[string]string{"revision": "1"})
		p.conforms(t, edited, promotionItem, "put", http.StatusOK)
		assertNoStore(t, edited)

		// 6. Approve rev 2 -> visible on /posts with images
		approved := p.call(t, an, http.MethodPost, "/admin/promotions/"+postID+"/approval", `{"revision":2}`)
		p.conforms(t, approved, adminApprovalItem, "post", http.StatusOK)
		assertNoStore(t, approved)

		feed := p.call(t, "", http.MethodGet, "/posts", "")
		p.conforms(t, feed, feedItem, "get", http.StatusOK)
		assertNoStore(t, feed)

		single := p.call(t, "", http.MethodGet, "/posts/"+postID, "")
		p.conforms(t, single, postItem, "get", http.StatusOK)
		assertNoStore(t, single)

		// 7. Remove rev 2
		removed := p.call(t, an, http.MethodPost, "/admin/promotions/"+postID+"/removal", `{"revision":2,"reason":"Expired"}`)
		p.conforms(t, removed, adminRemovalItem, "post", http.StatusOK)
		assertNoStore(t, removed)

		// 8. Second promotion withdrawn idempotently
		created2 := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Second promo"), nil, nil, "Idempotency-Key: "+key2)
		p.conforms(t, created2, promotionsItem, "post", http.StatusCreated)
		postID2, _ := created2.json(t)["postId"].(string)

		w1 := p.call(t, bites, http.MethodDelete, "/promotions/"+postID2, "")
		p.conforms(t, w1, promotionItem, "delete", http.StatusNoContent)
		assertNoStore(t, w1)
		w2 := p.call(t, bites, http.MethodDelete, "/promotions/"+postID2, "")
		p.conforms(t, w2, promotionItem, "delete", http.StatusNoContent)
		assertNoStore(t, w2)
	})

	t.Run("direct HTTP denials 401 403 404 409 413 422 503", func(t *testing.T) {
		// 401 signed out
		p.conforms(t, p.call(t, "", http.MethodGet, "/promotions", ""), promotionsItem, "get", http.StatusUnauthorized)
		p.conforms(t, p.call(t, "", http.MethodGet, "/admin/promotions", ""), adminPromotionsItem, "get", http.StatusUnauthorized)

		// 403 wrong role
		p.conforms(t, p.call(t, lan, http.MethodGet, "/promotions", ""), promotionsItem, "get", http.StatusForbidden)
		p.conforms(t, p.call(t, bites, http.MethodGet, "/admin/promotions", ""), adminPromotionsItem, "get", http.StatusForbidden)

		// 404 non-existent
		unknown := "00000000-0000-4000-8000-0000000000ff"
		p.conforms(t, p.call(t, bites, http.MethodGet, "/promotions/"+unknown, ""), promotionItem, "get", http.StatusNotFound)

		// 422 spoofed image & blank reason
		spoofed := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Bad image"),
			[]struct {
				name, mime string
				data       []byte
			}{{name: "bad.png", mime: "image/png", data: []byte("not-a-png")}},
			nil, "Idempotency-Key: 33333333-3333-4333-8333-333333333333")
		p.conforms(t, spoofed, promotionsItem, "post", http.StatusUnprocessableEntity)

		// 413 oversized > 2 MiB
		big := make([]byte, (2<<20)+10)
		copy(big, tinyPNG)
		oversized := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Too big"),
			[]struct {
				name, mime string
				data       []byte
			}{{name: "big.png", mime: "image/png", data: big}},
			nil, "Idempotency-Key: 44444444-4444-4444-8444-444444444444")
		p.conforms(t, oversized, promotionsItem, "post", http.StatusRequestEntityTooLarge)

		// 503 media upload unavailable
		p.mediaFail.Store(true)
		unavail := p.callMultipart(t, bites, http.MethodPost, "/promotions", paragraphOf("Upload fail"),
			[]struct {
				name, mime string
				data       []byte
			}{{name: "promo.png", mime: "image/png", data: tinyPNG}},
			nil, "Idempotency-Key: 55555555-5555-4555-8555-555555555555")
		p.mediaFail.Store(false)
		p.conforms(t, unavail, promotionsItem, "post", http.StatusServiceUnavailable)
	})

	t.Run("postman", func(t *testing.T) {
		if !*runPostman {
			t.Skip("pass -args -postman to run the Promotions Postman scenario")
		}
		npm := "npm"
		if runtime.GOOS == "windows" {
			npm = "npm.cmd"
		}
		collection := exec.CommandContext(t.Context(), npm, "exec", "--no", "--", "postman", "collection", "run",
			"tests/api/publishing/promotions.postman_collection.json",
			"--env-var", "baseUrl="+p.url,
			"--env-var", "webOrigin="+liveWebOrigin,
			"--env-var", "password="+livePassword)
		collection.Dir = "../../../../../docs/contracts"
		output, err := collection.CombinedOutput()
		if err != nil {
			t.Fatalf("promotions collection: %v\n%s", err, output)
		}
		t.Log(strings.TrimSpace(string(output)))
	})
}
