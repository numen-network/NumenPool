// Separate Unix-socket signer. No network RPC and no private key in pool config.
// The operator starts it manually and unlocks an encrypted dedicated Ed25519 key.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/tyler-smith/go-bip39"
	"golang.org/x/crypto/pbkdf2"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/numen-network/numen-pool/internal/numenpayout"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/term"
)

type encryptedKey struct {
	Algorithm  string `json:"algorithm,omitempty"`
	Version    int    `json:"version"`
	Address    string `json:"address"`
	Salt       string `json:"salt"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func password(prompt string) ([]byte, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return nil, errors.New("interactive terminal required")
	}
	fmt.Fprint(os.Stderr, prompt)
	p, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	return p, err
}
func aead(p, salt []byte) (cipher.AEAD, error) {
	key, err := scrypt.Key(p, salt, 32768, 8, 1, 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func initKey(path, expected string, importing bool, algorithm, format string) error {
	if !filepath.IsAbs(path) {
		return errors.New("key path must be absolute")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("key file already exists or cannot be inspected")
	}
	if algorithm != "ed25519" && algorithm != "sr25519" {
		return errors.New("unsupported algorithm")
	}
	seed := make([]byte, 32)
	defer clear(seed)
	var addr string
	for {
		if importing {
			raw, err := password("Wallet secret (hidden; never share it): ")
			if err != nil {
				return err
			}
			valid := false
			switch format {
			case "raw":
				hexSeed := bytesTrimPrefix(raw)
				if len(hexSeed) == 64 {
					_, err = hex.Decode(seed, hexSeed)
					valid = err == nil
				}
			case "mnemonic":
				entropy, e := bip39.EntropyFromMnemonic(strings.Join(strings.Fields(string(raw)), " "))
				if e == nil {
					extra, e := password("Mnemonic derivation password (Enter if none): ")
					if e != nil {
						clear(raw)
						clear(entropy)
						return e
					}
					derived := pbkdf2.Key(entropy, append([]byte("mnemonic"), extra...), 2048, 64, sha512.New)
					copy(seed, derived)
					clear(derived)
					clear(extra)
					clear(entropy)
					valid = true
				}
			default:
				clear(raw)
				return errors.New("unsupported seed format")
			}
			clear(raw)
			if !valid {
				clear(seed)
				fmt.Fprintln(os.Stderr, "Invalid wallet secret for selected format. Try again or Ctrl+C to change format.")
				continue
			}
		} else if _, err := rand.Read(seed); err != nil {
			return err
		}
		var err error
		addr, err = seedAddress(seed, algorithm)
		if err != nil {
			return err
		}
		if importing && (expected == "" || addr != expected) {
			clear(seed)
			fmt.Fprintln(os.Stderr, "Secret does not match configured reward address. Retry or Ctrl+C to correct settings.")
			continue
		}
		break
	}
	var p []byte
	for {
		var err error
		p, err = password("New signer passphrase (at least 8 characters; encrypts wallet locally): ")
		if err != nil {
			return err
		}
		if len([]rune(string(p))) < 8 {
			clear(p)
			fmt.Fprintln(os.Stderr, "Passphrase too short. Try again.")
			continue
		}
		confirm, err := password("Confirm passphrase: ")
		if err != nil {
			clear(p)
			return err
		}
		match := subtle.ConstantTimeCompare(p, confirm) == 1
		clear(confirm)
		if !match {
			clear(p)
			fmt.Fprintln(os.Stderr, "Passphrases differ. Try again.")
			continue
		}
		break
	}
	defer clear(p)
	salt := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	c, err := aead(p, salt)
	if err != nil {
		return err
	}
	nonce := make([]byte, c.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return err
	}
	enc := encryptedKey{Algorithm: algorithm, Version: 2, Address: addr, Salt: hex.EncodeToString(salt), Nonce: hex.EncodeToString(nonce), Ciphertext: hex.EncodeToString(c.Seal(nil, nonce, seed, []byte(addr+":"+algorithm)))}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err = json.NewEncoder(f).Encode(enc); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	err = parent.Sync()
	parent.Close()
	if err != nil {
		return err
	}
	fmt.Println("Dedicated signer address:", addr)
	fmt.Println("Back up the encrypted key file. No seed was printed.")
	return nil
}

var passFile string

func validPasswordFile(path string, st os.FileInfo) bool {
	if !st.Mode().IsRegular() || st.Size() > 4096 {
		return false
	}

	if st.Mode().Perm()&0077 == 0 {
		return true
	}

	const dir = "/run/credentials/numen-signer.service"

	if os.Getenv("CREDENTIALS_DIRECTORY") != dir ||
		path != filepath.Join(dir, "wallet-password") ||
		st.Mode().Perm() != 0440 {
		return false
	}

	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok || owner.Uid != 0 || owner.Gid != 0 {
		return false
	}

	parent, err := os.Lstat(dir)
	if err != nil || !parent.IsDir() ||
		parent.Mode().Perm()&0027 != 0 {
		return false
	}

	parentOwner, ok := parent.Sys().(*syscall.Stat_t)
	return ok && parentOwner.Uid == 0 && parentOwner.Gid == 0
}

func unlock(path string) ([]byte, string, string, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, "", "", err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 16384 {
		return nil, "", "", errors.New("key file must be private regular file")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", "", err
	}
	var k encryptedKey
	if err = json.Unmarshal(b, &k); err != nil || (k.Version != 1 && k.Version != 2) {
		return nil, "", "", errors.New("invalid key file")
	}
	var p []byte
	if passFile == "" {
		p, err = password("Signer passphrase: ")
	} else {
		var st os.FileInfo
		st, err = os.Lstat(passFile)
		if err == nil && !validPasswordFile(passFile, st) {
			err = errors.New("password file must be private regular file")
		}
		if err == nil {
			p, err = os.ReadFile(passFile)
		}
	}
	if err != nil {
		return nil, "", "", err
	}
	defer clear(p)
	salt, e1 := hex.DecodeString(k.Salt)
	nonce, e2 := hex.DecodeString(k.Nonce)
	data, e3 := hex.DecodeString(k.Ciphertext)
	if e1 != nil || e2 != nil || e3 != nil || len(salt) != 32 || len(nonce) != 12 || len(data) != 48 {
		return nil, "", "", errors.New("invalid encrypted key")
	}
	c, err := aead(p, salt)
	if err != nil {
		return nil, "", "", err
	}
	aad := k.Address
	if k.Version == 1 {
		k.Algorithm = "ed25519"
	} else {
		aad += ":" + k.Algorithm
	}
	seed, err := c.Open(nil, nonce, data, []byte(aad))
	if err != nil {
		return nil, "", "", errors.New("key unlock failed")
	}
	addr, err := seedAddress(seed, k.Algorithm)
	if err != nil || addr != k.Address {
		clear(seed)
		return nil, "", "", errors.New("key identity mismatch")
	}
	return seed, addr, k.Algorithm, nil
}
func serve(keyPath, socket, genesis, limit, daily, state, expected string, shared bool) error {
	dailyMax, err := numenpayout.Atomic(daily)
	if err != nil || dailyMax.Cmp(new(big.Int).Mul(big.NewInt(172800), big.NewInt(1000000000000000000))) > 0 {
		return errors.New("daily signing limit must be 0–172800 NUMN")
	}
	if state == "" {
		state = keyPath + ".budget"
	}
	if !filepath.IsAbs(state) || state == keyPath || state == passFile {
		return errors.New("invalid budget path")
	}
	perm := os.FileMode(0600)
	forbidden := os.FileMode(0077)
	if shared {
		perm = 0660
		forbidden = 0027
	}

	if !filepath.IsAbs(socket) || !filepath.IsAbs(keyPath) {
		return errors.New("absolute key/socket paths required")
	}
	if _, err := numenpayout.HashBytes(genesis); err != nil {
		return err
	}
	max, err := numenpayout.Atomic(limit)
	if err != nil || max.Sign() == 0 {
		return errors.New("positive signer maximum required")
	}
	parent, err := os.Stat(filepath.Dir(socket))
	if err != nil || !parent.IsDir() || parent.Mode().Perm()&forbidden != 0 {
		return errors.New("socket directory must be private (chmod 700)")
	}
	if _, err = os.Lstat(socket); !os.IsNotExist(err) {
		return errors.New("socket already exists; inspect before removing")
	}
	key, addr, algorithm, err := unlock(keyPath)
	if err != nil {
		return err
	}
	defer clear(key)
	if expected != "" && addr != expected {
		return errors.New("signer wallet address mismatch")
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer l.Close()
	defer os.Remove(socket)
	if err = os.Chmod(socket, perm); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/sign", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			http.Error(w, "method not allowed", 405)
			return
		}
		var req numenpayout.Request
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		d.DisallowUnknownFields()
		if err := d.Decode(&req); err != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if err := d.Decode(new(any)); err != io.EOF {
			http.Error(w, "trailing input", 400)
			return
		}
		total, err := req.ValidateNew()
		if err != nil || req.Genesis != genesis || req.Sender != addr || total.Cmp(max) > 0 {
			http.Error(w, "signing policy rejected", 403)
			return
		}
		if err = charge(state, time.Now(), total, dailyMax); err != nil {
			http.Error(w, "signing budget unavailable", 429)
			return
		}
		var raw []byte
		if algorithm == "sr25519" {
			raw, err = req.SignSr(key)
		} else {
			priv := ed25519.NewKeyFromSeed(key)
			raw, err = req.Sign(priv)
			clear(priv)
		}
		if err != nil {
			http.Error(w, "signing failed", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(numenpayout.Response{Extrinsic: numenpayout.Hex(raw)})
	})
	s := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 4096}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	go func() { <-sig; _ = s.Close() }()
	fmt.Println("Signer ready for", addr)
	err = s.Serve(l)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: numen-payout-signer init --key /absolute/file | serve --key /absolute/file --socket /private/signer.sock --genesis 0x... --max-atomic ...")
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	algorithm := fs.String("algorithm", "ed25519", "ed25519 or sr25519")
	format := fs.String("format", "raw", "raw or mnemonic")
	expected := fs.String("address", "", "expected reward address for import")
	key := fs.String("key", "", "encrypted key file")
	socket := fs.String("socket", "", "private Unix socket")
	genesis := fs.String("genesis", "", "exact chain genesis hash")
	limit := fs.String("max-atomic", "", "max batch amount atomic")
	daily := fs.String("daily-atomic", "172800000000000000000000", "UTC daily signature limit; 0 disables cap")
	state := fs.String("budget", "", "absolute budget path")
	shared := fs.Bool("group-socket", false, "allow dedicated pool group")
	fs.StringVar(&passFile, "password-file", "", "private file containing exact passphrase")
	_ = fs.Parse(os.Args[2:])
	var err error
	switch os.Args[1] {
	case "init":
		err = initKey(*key, "", false, *algorithm, *format)
	case "import":
		err = initKey(*key, *expected, true, *algorithm, *format)
	case "check":
		var private []byte
		var addr string
		private, addr, _, err = unlock(*key)
		clear(private)
		if err == nil && (*expected == "" || addr != *expected) {
			err = errors.New("signer wallet address mismatch")
		}
	case "serve":
		err = serve(*key, *socket, *genesis, *limit, *daily, *state, *expected, *shared)
	default:
		err = errors.New("unknown signer command")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func bytesTrimPrefix(b []byte) []byte {
	if len(b) >= 2 && string(b[:2]) == "0x" {
		return b[2:]
	}
	return b
}
func seedAddress(seed []byte, algorithm string) (string, error) {
	switch algorithm {
	case "ed25519":
		k := ed25519.NewKeyFromSeed(seed)
		defer clear(k)
		return numenpayout.Address(k.Public().(ed25519.PublicKey))
	case "sr25519":
		p, err := numenpayout.SrPublic(seed)
		if err != nil {
			return "", err
		}
		return numenpayout.Address(p)
	default:
		return "", errors.New("unsupported algorithm")
	}
}
