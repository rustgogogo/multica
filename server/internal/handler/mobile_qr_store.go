package handler

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	// MobileQRCodeTTL is the validity window for a one-time mobile QR sign-in code.
	MobileQRCodeTTL = 2 * time.Minute

	mobileQRHashTag     = "{mobile_qr}"
	mobileQRCodePrefix  = "mul:" + mobileQRHashTag + ":code:"
	mobileQRUserPrefix  = "mul:" + mobileQRHashTag + ":user:"
	mobileQRSecretBytes = 32
)

// ErrInvalidMobileQRCode is returned when a mobile QR code is missing, malformed,
// expired, superseded, or already redeemed.
var ErrInvalidMobileQRCode = errors.New("invalid or expired mobile QR code")

// MobileQRStore manages short-lived, single-use mobile QR pairing codes.
type MobileQRStore interface {
	Create(ctx context.Context, userID string, ttl time.Duration) (code string, expiresAt time.Time, err error)
	Consume(ctx context.Context, code string) (userID string, err error)
}

func generateMobileQRCode() (string, error) {
	var buf [mobileQRSecretBytes]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate mobile QR code: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf[:]), nil
}

func hashMobileQRCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

type mobileQREntry struct {
	userID    string
	expiresAt time.Time
}

// MemoryMobileQRStore is an in-process MobileQRStore for single-node
// deployments and tests without Redis.
type MemoryMobileQRStore struct {
	mu           sync.Mutex
	now          func() time.Time
	byHash       map[string]mobileQREntry
	activeByUser map[string]string
}

func NewMemoryMobileQRStore() *MemoryMobileQRStore {
	return &MemoryMobileQRStore{
		now:          time.Now,
		byHash:       make(map[string]mobileQREntry),
		activeByUser: make(map[string]string),
	}
}

func (s *MemoryMobileQRStore) sweepLocked(now time.Time) {
	for h, entry := range s.byHash {
		if !now.Before(entry.expiresAt) {
			delete(s.byHash, h)
			if s.activeByUser[entry.userID] == h {
				delete(s.activeByUser, entry.userID)
			}
		}
	}
}

func (s *MemoryMobileQRStore) Create(_ context.Context, userID string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = MobileQRCodeTTL
	}
	code, err := generateMobileQRCode()
	if err != nil {
		return "", time.Time{}, err
	}
	h := hashMobileQRCode(code)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.sweepLocked(now)

	// Supersede any previously unredeemed code for the same user so only the
	// newest QR code shown on screen can be redeemed.
	if prevHash, ok := s.activeByUser[userID]; ok {
		delete(s.byHash, prevHash)
	}

	expiresAt := now.Add(ttl)
	s.byHash[h] = mobileQREntry{userID: userID, expiresAt: expiresAt}
	s.activeByUser[userID] = h
	return code, expiresAt, nil
}

func (s *MemoryMobileQRStore) Consume(_ context.Context, code string) (string, error) {
	if code == "" {
		return "", ErrInvalidMobileQRCode
	}
	h := hashMobileQRCode(code)

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.sweepLocked(now)

	entry, ok := s.byHash[h]
	if !ok {
		return "", ErrInvalidMobileQRCode
	}
	delete(s.byHash, h)
	if s.activeByUser[entry.userID] == h {
		delete(s.activeByUser, entry.userID)
	}
	if !now.Before(entry.expiresAt) {
		return "", ErrInvalidMobileQRCode
	}
	return entry.userID, nil
}

// RedisMobileQRStore backs single-use mobile QR codes in Redis so multi-replica
// deployments can mint a code on one pod and redeem it on another.
type RedisMobileQRStore struct {
	rdb redis.UniversalClient
}

func NewRedisMobileQRStore(rdb redis.UniversalClient) *RedisMobileQRStore {
	return &RedisMobileQRStore{rdb: rdb}
}

func mobileQRCodeKey(codeHash string) string { return mobileQRCodePrefix + codeHash }
func mobileQRUserKey(userID string) string   { return mobileQRUserPrefix + userID }

// createMobileQRScript replaces the user's prior active code (if any) and stores
// the new hash -> userID mapping atomically.
var createMobileQRScript = redis.NewScript(`
local prevHash = redis.call('GET', KEYS[1])
if prevHash then
    redis.call('DEL', ARGV[4] .. prevHash)
end
local ttl = tonumber(ARGV[3])
redis.call('SET', KEYS[2], ARGV[1], 'EX', ttl)
redis.call('SET', KEYS[1], ARGV[2], 'EX', ttl)
return 1
`)

// consumeMobileQRScript atomically pops the code hash so concurrent scans can
// never redeem the same QR code twice.
var consumeMobileQRScript = redis.NewScript(`
local userID = redis.call('GET', KEYS[1])
if not userID then
    return ''
end
redis.call('DEL', KEYS[1])
local userKey = ARGV[1] .. userID
if redis.call('GET', userKey) == ARGV[2] then
    redis.call('DEL', userKey)
end
return userID
`)

func (s *RedisMobileQRStore) Create(ctx context.Context, userID string, ttl time.Duration) (string, time.Time, error) {
	if ttl <= 0 {
		ttl = MobileQRCodeTTL
	}
	code, err := generateMobileQRCode()
	if err != nil {
		return "", time.Time{}, err
	}
	h := hashMobileQRCode(code)
	ttlSecs := int64(math.Ceil(ttl.Seconds()))
	if ttlSecs < 1 {
		ttlSecs = 1
	}

	expiresAt := time.Now().Add(time.Duration(ttlSecs) * time.Second)
	if err := createMobileQRScript.Run(
		ctx,
		s.rdb,
		[]string{mobileQRUserKey(userID), mobileQRCodeKey(h)},
		userID,
		h,
		ttlSecs,
		mobileQRCodePrefix,
	).Err(); err != nil {
		return "", time.Time{}, fmt.Errorf("store mobile QR code: %w", err)
	}
	return code, expiresAt, nil
}

func (s *RedisMobileQRStore) Consume(ctx context.Context, code string) (string, error) {
	if code == "" {
		return "", ErrInvalidMobileQRCode
	}
	h := hashMobileQRCode(code)
	res, err := consumeMobileQRScript.Run(
		ctx,
		s.rdb,
		[]string{mobileQRCodeKey(h)},
		mobileQRUserPrefix,
		h,
	).Text()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return "", ErrInvalidMobileQRCode
		}
		return "", fmt.Errorf("consume mobile QR code: %w", err)
	}
	if res == "" {
		return "", ErrInvalidMobileQRCode
	}
	return res, nil
}
