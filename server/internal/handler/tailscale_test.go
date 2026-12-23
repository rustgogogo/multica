package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/multica-ai/multica/server/internal/util/secretbox"
)

// Without MULTICA_TAILSCALE_SECRET_KEY every Tailscale endpoint answers 503
// before it touches the database or the request body.
func TestTailscaleEndpointsDisabledWithoutSecretKey(t *testing.T) {
	h := &Handler{}
	endpoints := map[string]http.HandlerFunc{
		"GetMyTailscaleKey":    h.GetMyTailscaleKey,
		"PutMyTailscaleKey":    h.PutMyTailscaleKey,
		"DeleteMyTailscaleKey": h.DeleteMyTailscaleKey,
	}
	for name, fn := range endpoints {
		rec := httptest.NewRecorder()
		fn(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d, want 503", name, rec.Code)
		}
	}
}

// SealWithAAD then OpenWithAAD must round-trip, and a different AAD must
// fail to open: the user-id binding prevents a ciphertext copied to another
// user from decrypting.
func TestTailscaleSecretBoxAADBinding(t *testing.T) {
	key := make([]byte, secretbox.KeySize)
	for i := range key {
		key[i] = byte(i + 1)
	}
	box, err := secretbox.New(key)
	if err != nil {
		t.Fatalf("secretbox.New: %v", err)
	}

	plaintext := []byte("tskey-auth-abcdef")
	aad := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	sealed, err := box.SealWithAAD(plaintext, aad)
	if err != nil {
		t.Fatalf("SealWithAAD: %v", err)
	}

	opened, err := box.OpenWithAAD(sealed, aad)
	if err != nil {
		t.Fatalf("OpenWithAAD: %v", err)
	}
	if string(opened) != string(plaintext) {
		t.Fatalf("round-trip mismatch: got %q, want %q", opened, plaintext)
	}

	// A different AAD (different user id) must fail to open.
	wrongAAD := []byte{16, 15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1}
	if _, err := box.OpenWithAAD(sealed, wrongAAD); err == nil {
		t.Fatal("OpenWithAAD with wrong AAD succeeded; expected authentication failure")
	}
}
